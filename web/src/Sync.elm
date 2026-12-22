module Sync exposing (Action(..), Change, Mark, Queue, Reply(..), Shown, boardShown, change, counting, decoder, discardRestored, dropLanded, empty, encode, line, marks, reply, restored, retryWait, tick, undo)

{-| The owner's changes on their way to docket: sent one at a time, oldest
first, each until docket takes it or refuses it, and laid over the board
meanwhile. Every function here is pure; the page sends what they return.
-}

import Board exposing (Card, Status(..))
import Dict exposing (Dict)
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode


{-| How an attempt at a change ended: taken at a log seq (0 when docket named
none), refused with docket's reason, or not known to have arrived.
-}
type Reply
    = Landed Int
    | Refused String
    | Failed


{-| What a change does. TakeBack names the change of this page it undoes, when
it is one.
-}
type Action
    = Pick String
    | Typed String
    | Park
    | TakeBack (Maybe String)


{-| What a card shows of its state.
-}
type alias Shown =
    { status : Status
    , answer : String
    }


{-| One change to one card: what the card showed before it and shows with it.
-}
type alias Change =
    { id : String
    , card : String
    , action : Action
    , before : Shown
    , shows : Shown
    }


{-| A card as the page draws it while a change or a refusal is on it.
-}
type alias Mark =
    { card : Card
    , unsent : Bool
    , refused : Maybe String
    }


{-| The head of the pending changes is out, or waits this many seconds to be
sent again.
-}
type Phase
    = Out
    | Waiting Int


type alias LandedChange =
    { seq : Int
    , change : Change
    }


{-| pending is oldest first; landed holds the changes docket took that the
board does not show yet; past is every pick and park made since load whose take
back docket has not yet settled, newest first. A paused queue was restored from a
report and never sends its changes.
-}
type Queue
    = Queue
        { made : Int
        , pending : List Change
        , landed : List LandedChange
        , past : List Change
        , refusals : Dict String String
        , phase : Phase
        , failures : Int
        , paused : Bool
        }


empty : Queue
empty =
    Queue
        { made = 0
        , pending = []
        , landed = []
        , past = []
        , refusals = Dict.empty
        , phase = Out
        , failures = 0
        , paused = False
        }


{-| The seconds to wait after the nth failed attempt: 1, 2, 4, 8, then 10.
-}
retryWait : Int -> Int
retryWait n =
    min 10 (2 ^ min 4 (n - 1))


{-| Adds the owner's change to a card that shows `current`; returns the queue
and the change to send now, if any.
-}
change : String -> String -> Action -> Shown -> Queue -> ( Queue, Maybe Change )
change page card action current (Queue queue) =
    let
        shows =
            case action of
                Pick answer ->
                    { status = Answered, answer = answer }

                Typed answer ->
                    { status = Answered, answer = answer }

                Park ->
                    { status = Later, answer = "" }

                TakeBack _ ->
                    current

        ( made, added ) =
            newChange page card action { before = current, shows = shows } queue.made
    in
    enqueue added (Queue { queue | made = made, past = added :: queue.past })


newChange : String -> String -> Action -> { before : Shown, shows : Shown } -> Int -> ( Int, Change )
newChange page card action states made =
    ( made + 1
    , { id = page ++ ":" ++ String.fromInt (made + 1)
      , card = card
      , action = action
      , before = states.before
      , shows = states.shows
      }
    )


enqueue : Change -> Queue -> ( Queue, Maybe Change )
enqueue added (Queue queue) =
    ( Queue { queue | pending = queue.pending ++ [ added ], refusals = Dict.remove added.card queue.refusals }
    , if List.isEmpty queue.pending then
        Just added

      else
        Nothing
    )


{-| Takes back a change on the card of the newest change the queue holds, or
else on `boardUndo`'s card. A newest change that is not in flight is removed;
otherwise a take back is queued. Nothing when there is no such card; otherwise
the card, the queue and the change to send now, if any.
-}
undo : String -> Maybe String -> (String -> Shown) -> Queue -> Maybe ( String, ( Queue, Maybe Change ) )
undo page boardUndo shownOn (Queue queue) =
    case List.head (List.reverse (List.map .change queue.landed ++ queue.pending)) of
        Just newest ->
            Just
                ( newest.card
                , if newestIsIdle (Queue queue) then
                    ( remove newest (Queue queue), Nothing )

                  else
                    takeBack page newest.card (shownOn newest.card) (Queue queue)
                )

        Nothing ->
            boardUndo
                |> Maybe.map (\card -> ( card, takeBack page card (shownOn card) (Queue queue) ))


{-| Whether there is a newest pending change and no attempt of it is out: it is
behind the head, or is the head waiting to be sent again.
-}
newestIsIdle : Queue -> Bool
newestIsIdle (Queue queue) =
    case ( queue.pending, queue.phase ) of
        ( [], _ ) ->
            False

        ( [ _ ], Out ) ->
            False

        _ ->
            True


{-| Forgets the newest pending change. Without a head left, the wait ends too.
-}
remove : Change -> Queue -> Queue
remove newest (Queue queue) =
    let
        pending =
            without newest.id queue.pending

        removed =
            { queue
                | pending = pending
                , past = without newest.id queue.past
                , refusals = Dict.remove newest.card queue.refusals
            }
    in
    if List.isEmpty pending then
        Queue { removed | phase = Out, failures = 0 }

    else
        Queue removed


{-| Queues a take back on a card. When the card still shows what this page last
made of it, it goes back to what it showed before; otherwise it stays as shown
until docket replies.
-}
takeBack : String -> String -> Shown -> Queue -> ( Queue, Maybe Change )
takeBack page card current (Queue queue) =
    let
        beingTakenBack c =
            List.any (\p -> p.action == TakeBack (Just c.id)) queue.pending

        own =
            queue.past
                |> List.filter (\c -> c.card == card && not (beingTakenBack c))
                |> List.head
                |> Maybe.andThen
                    (\c ->
                        if c.shows == current then
                            Just c

                        else
                            Nothing
                    )

        ( made, added ) =
            newChange page card (TakeBack (Maybe.map .id own)) { before = current, shows = Maybe.withDefault current (Maybe.map .before own) } queue.made
    in
    enqueue added (Queue { queue | made = made })


without : String -> List Change -> List Change
without id =
    List.filter (\c -> c.id /= id)


{-| Applies the reply to the attempt at the change with this id, on a page whose
board is at boardSeq. Nothing when that change is not the one out; otherwise the
queue, the change replied to and the next change to send, if any.
-}
reply : String -> Reply -> Int -> Queue -> Maybe ( Queue, Change, Maybe Change )
reply id outcome boardSeq (Queue queue) =
    case queue.pending of
        head :: rest ->
            if head.id /= id then
                Nothing

            else
                case outcome of
                    Failed ->
                        let
                            failures =
                                queue.failures + 1
                        in
                        Just ( Queue { queue | failures = failures, phase = Waiting (retryWait failures) }, head, Nothing )

                    Landed seq ->
                        let
                            landed =
                                if seq > boardSeq then
                                    queue.landed ++ [ { seq = seq, change = head } ]

                                else
                                    queue.landed
                        in
                        Just (moveTo rest head (Queue { queue | landed = landed }))

                    Refused why ->
                        let
                            later =
                                rest
                                    |> List.filter (\c -> c.action /= TakeBack (Just head.id))
                                    |> List.map (unshow head)

                            past =
                                without head.id queue.past
                                    |> List.map
                                        (\c ->
                                            if List.any (\l -> l.id == c.id) later then
                                                unshow head c

                                            else
                                                c
                                        )
                        in
                        Just (moveTo later head (Queue { queue | past = past, refusals = Dict.insert head.card why queue.refusals }))

        [] ->
            Nothing


{-| A change made after a refused one on the same card, no longer showing the
refused one's state: the card shows what it did before that. A pick or park
keeps what it shows itself.
-}
unshow : Change -> Change -> Change
unshow refused later =
    let
        instead shown =
            if shown == refused.shows then
                refused.before

            else
                shown
    in
    if later.card /= refused.card then
        later

    else
        { later
            | before = instead later.before
            , shows =
                case later.action of
                    TakeBack _ ->
                        instead later.shows

                    _ ->
                        later.shows
        }


{-| Puts the head behind and the rest in line, the first of them out.
-}
moveTo : List Change -> Change -> Queue -> ( Queue, Change, Maybe Change )
moveTo rest done (Queue queue) =
    let
        past =
            case done.action of
                TakeBack (Just target) ->
                    without target queue.past

                _ ->
                    queue.past
    in
    ( Queue { queue | pending = rest, past = past, phase = Out, failures = 0 }, done, List.head rest )


{-| Counts down one second; returns the head to send again when the wait ends.
-}
tick : Queue -> ( Queue, Maybe Change )
tick (Queue queue) =
    case ( queue.paused, queue.phase ) of
        ( False, Waiting seconds ) ->
            if seconds <= 1 then
                ( Queue { queue | phase = Out }, List.head queue.pending )

            else
                ( Queue { queue | phase = Waiting (seconds - 1) }, Nothing )

        _ ->
            ( Queue queue, Nothing )


{-| Whether a wait is counting down, so that the page ticks it.
-}
counting : Queue -> Bool
counting (Queue queue) =
    case queue.phase of
        Waiting _ ->
            not queue.paused

        Out ->
            False


{-| Forgets every landed change, as a whole board shows them all.
-}
dropLanded : Queue -> Queue
dropLanded (Queue queue) =
    Queue { queue | landed = [] }


{-| Forgets the landed changes a board at this seq shows, and the refusals of
cards it no longer holds.
-}
boardShown : Int -> List String -> Queue -> Queue
boardShown seq cards (Queue queue) =
    Queue
        { queue
            | landed = List.filter (\l -> l.seq > seq) queue.landed
            , refusals = Dict.filter (\card _ -> List.member card cards) queue.refusals
        }


{-| A report's saved queue on the live page: shown as saved, paused, and
numbering new changes as the live page does.
-}
restored : Queue -> Queue -> Queue
restored (Queue live) (Queue saved) =
    Queue { saved | made = live.made, paused = True }


{-| The queue the owner's change acts on: a restored one loses its saved changes
and its pick history, keeping its refusals; any other is unchanged.
-}
discardRestored : Queue -> Queue
discardRestored (Queue queue) =
    if queue.paused then
        let
            (Queue fresh) =
                empty
        in
        Queue { fresh | made = queue.made, refusals = queue.refusals }

    else
        Queue queue


{-| The line about the changes not yet taken; Nothing when there is none.
-}
line : Queue -> Maybe String
line (Queue queue) =
    case List.length queue.pending of
        0 ->
            Nothing

        count ->
            let
                changes =
                    if count == 1 then
                        "1 change"

                    else
                        String.fromInt count ++ " changes"

                wait =
                    if count == 1 then
                        " waits"

                    else
                        " wait"
            in
            case queue.phase of
                Out ->
                    Just ("Sending " ++ changes ++ "…")

                Waiting seconds ->
                    Just ("No connection: " ++ changes ++ wait ++ " to send. Retrying in " ++ String.fromInt seconds ++ " s.")


{-| The marks of the cards that have a change or a refusal on them, by card id.
The newest change of a card wins; a card that left the board keeps its state.
-}
marks : List Card -> Queue -> Dict String Mark
marks cards (Queue queue) =
    let
        shows =
            (List.map .change queue.landed ++ queue.pending)
                |> List.map (\c -> ( c.card, c.shows ))
                |> Dict.fromList

        unsent =
            List.map .card queue.pending

        markOf card =
            let
                mark =
                    { card = Maybe.withDefault card (Maybe.map (laidOver card) (Dict.get card.id shows))
                    , unsent = List.member card.id unsent
                    , refused = Dict.get card.id queue.refusals
                    }
            in
            if Dict.member card.id shows || mark.refused /= Nothing then
                Just ( card.id, mark )

            else
                Nothing
    in
    if Dict.isEmpty shows && Dict.isEmpty queue.refusals then
        Dict.empty

    else
        Dict.fromList (List.filterMap markOf cards)


laidOver : Card -> Shown -> Card
laidOver card shown =
    if card.status == Sent || card.status == Withdrawn then
        card

    else
        { card | status = shown.status, answer = shown.answer }


{-| The queue as a report keeps it; Nothing when it is empty.
-}
encode : Queue -> Maybe Encode.Value
encode (Queue queue) =
    if Queue queue == empty then
        Nothing

    else
        Just
            (Encode.object
                [ ( "made", Encode.int queue.made )
                , ( "pending", Encode.list encodeChange queue.pending )
                , ( "landed", Encode.list encodeLanded queue.landed )
                , ( "past", Encode.list encodeChange queue.past )
                , ( "refusals", Encode.dict identity Encode.string queue.refusals )
                , ( "wait"
                  , case queue.phase of
                        Out ->
                            Encode.int 0

                        Waiting seconds ->
                            Encode.int seconds
                  )
                , ( "failures", Encode.int queue.failures )
                , ( "paused", Encode.bool queue.paused )
                ]
            )


encodeLanded : LandedChange -> Encode.Value
encodeLanded landed =
    Encode.object [ ( "seq", Encode.int landed.seq ), ( "change", encodeChange landed.change ) ]


encodeChange : Change -> Encode.Value
encodeChange c =
    Encode.object
        [ ( "id", Encode.string c.id )
        , ( "card", Encode.string c.card )
        , ( "action", encodeAction c.action )
        , ( "before", encodeShown c.before )
        , ( "shows", encodeShown c.shows )
        ]


encodeAction : Action -> Encode.Value
encodeAction action =
    Encode.object
        (case action of
            Pick answer ->
                [ ( "type", Encode.string "pick" ), ( "answer", Encode.string answer ) ]

            Typed answer ->
                [ ( "type", Encode.string "typed" ), ( "answer", Encode.string answer ) ]

            Park ->
                [ ( "type", Encode.string "park" ) ]

            TakeBack target ->
                ( "type", Encode.string "takeBack" )
                    :: (target |> Maybe.map (\id -> [ ( "of", Encode.string id ) ]) |> Maybe.withDefault [])
        )


encodeShown : Shown -> Encode.Value
encodeShown shown =
    Encode.object [ ( "status", Board.encodeStatus shown.status ), ( "answer", Encode.string shown.answer ) ]


{-| Reads back what encode wrote.
-}
decoder : Decoder Queue
decoder =
    Decode.map8
        (\made pending landed past refusals wait failures paused ->
            Queue
                { made = made
                , pending = pending
                , landed = landed
                , past = past
                , refusals = refusals
                , phase =
                    if wait == 0 then
                        Out

                    else
                        Waiting wait
                , failures = failures
                , paused = paused
                }
        )
        (Decode.field "made" Decode.int)
        (Decode.field "pending" (Decode.list changeDecoder))
        (Decode.field "landed" (Decode.list (Decode.map2 LandedChange (Decode.field "seq" Decode.int) (Decode.field "change" changeDecoder))))
        (Decode.field "past" (Decode.list changeDecoder))
        (Decode.field "refusals" (Decode.dict Decode.string))
        (Decode.field "wait" Decode.int)
        (Decode.field "failures" Decode.int)
        (Decode.field "paused" Decode.bool)


changeDecoder : Decoder Change
changeDecoder =
    Decode.map5 Change
        (Decode.field "id" Decode.string)
        (Decode.field "card" Decode.string)
        (Decode.field "action" actionDecoder)
        (Decode.field "before" shownDecoder)
        (Decode.field "shows" shownDecoder)


actionDecoder : Decoder Action
actionDecoder =
    Decode.field "type" Decode.string
        |> Decode.andThen
            (\name ->
                case name of
                    "pick" ->
                        Decode.map Pick (Decode.field "answer" Decode.string)

                    "typed" ->
                        Decode.map Typed (Decode.field "answer" Decode.string)

                    "park" ->
                        Decode.succeed Park

                    "takeBack" ->
                        Decode.map TakeBack (Decode.maybe (Decode.field "of" Decode.string))

                    _ ->
                        Decode.fail ("unknown change action " ++ name)
            )


shownDecoder : Decoder Shown
shownDecoder =
    Decode.map2 Shown
        (Decode.field "status" Board.statusDecoder)
        (Decode.field "answer" Decode.string)
