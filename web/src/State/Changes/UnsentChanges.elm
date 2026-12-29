module State.Changes.UnsentChanges exposing (LandedChange, Phase(..), Queue(..), add, boardShown, closeAsked, closeUnsent, contents, counting, decoder, discardRestored, dropLanded, dropRefusedMessage, empty, follow, followSlots, forgetLog, placeRefusals, refusals, renameUnsent, reply, restored, retryWait, sending, settingSlots, switching, tick, toSend, undo, unsettled, unshown)

{-| The owner's changes on their way to docket: sent one at a time, oldest
first, each until docket takes it or refuses it, and laid over the snapshot
meanwhile. The pending ones are also kept in the page's storage, so that a
reloaded page sends them. Every function here is pure; the page sends and stores
what they return.
-}

import Json.Decode as Decode exposing (Decoder)
import Set exposing (Set)
import State.Changes.Change as Change exposing (Action(..), Change, Reply(..), Shown)
import State.Changes.Refusals as Refusals exposing (Refusals)
import State.Changes.SessionMessages as SessionMessages exposing (RefusedMessage)
import State.Snapshot as Snapshot exposing (Snapshot)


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
snapshot does not show yet; past is every pick and park made since load whose
take back docket has not yet settled, newest first; refusals holds why docket
refused changes, messages apart, and refusedMessages the refused messages,
oldest first; stored names the pending changes an earlier load of the page left
in storage. seen names the pending and landed messages that a snapshot has
shown; it is not saved. A paused queue was restored from a report and never
sends its changes.
-}
type Queue
    = Queue
        { made : Int
        , pending : List Change
        , landed : List LandedChange
        , past : List Change
        , refusals : Refusals
        , refusedMessages : List RefusedMessage
        , seen : Set String
        , stored : Set String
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
        , refusals = Refusals.empty
        , refusedMessages = []
        , seen = Set.empty
        , stored = Set.empty
        , phase = Out
        , failures = 0
        , paused = False
        }


{-| The pending change to send without a new one being made: the head, unless it
waits to be sent again or the queue is paused.
-}
toSend : Queue -> Maybe Change
toSend (Queue queue) =
    if queue.paused || queue.phase /= Out then
        Nothing

    else
        List.head queue.pending


{-| The seconds to wait after the nth failed attempt: 1, 2, 4, 8, then 10.
-}
retryWait : Int -> Int
retryWait n =
    min 10 (2 ^ min 4 (n - 1))


{-| Adds what the owner asks for, on the page of this id with these running
sessions, and forgets why the last one refused at its place was refused;
returns the queue and the change to send now, if any. A kind asked once, such as
a Close, leaves the queue as it was while an equal one is pending, or taken and
not yet shown by the snapshot.
-}
add : String -> List Snapshot.Running -> Change.Draft -> Queue -> ( Queue, Maybe Change )
add page running draft (Queue queue) =
    let
        about : Change.About
        about =
            Change.about draft.action
    in
    if about.once && List.any (\c -> c.action == draft.action) (unshown (Queue queue)) then
        ( Queue queue, Nothing )

    else
        let
            ( made, added ) =
                Change.newChange page draft.card draft.action { before = draft.shown, shows = Maybe.withDefault draft.shown about.shows } queue.made

            ended : Refusals
            ended =
                Change.refusedOn draft.card draft.action
                    |> Maybe.map (\place -> Refusals.endRefusal running place queue.refusals)
                    |> Maybe.withDefault queue.refusals

            past : List Change
            past =
                if about.past then
                    added :: queue.past

                else
                    queue.past
        in
        enqueue added (Queue { queue | made = made, past = past, refusals = ended })


{-| Why docket refused the changes it did, messages apart.
-}
refusals : Queue -> Refusals
refusals (Queue queue) =
    queue.refusals


{-| What SessionMessages, RemovedSessions and ChangedThreads read of the queue:
the changes docket took that the snapshot does not show yet and the pending
ones, each oldest first, and what else they need.
-}
contents : Queue -> { landed : List Change, pending : List Change, paused : Bool, seen : Set String, refusedMessages : List RefusedMessage, refusals : Refusals }
contents (Queue queue) =
    { landed = List.map .change queue.landed
    , pending = queue.pending
    , paused = queue.paused
    , seen = queue.seen
    , refusedMessages = queue.refusedMessages
    , refusals = queue.refusals
    }


{-| The changes the snapshot does not show yet, oldest first.
-}
unshown : Queue -> List Change
unshown (Queue queue) =
    List.map .change queue.landed ++ queue.pending


{-| The changes docket has not taken, oldest first.
-}
pending : Queue -> List Change
pending (Queue queue) =
    queue.pending


{-| What the newest SwitchScheduler the snapshot does not show yet turns the
scheduler to, and whether any switch is still to be taken; Nothing for the
former when there is none.
-}
switching : Queue -> { on : Maybe Bool, unsent : Bool }
switching queue =
    let
        turnsTo : Change -> Maybe Bool
        turnsTo c =
            case c.action of
                SwitchScheduler switch ->
                    Just switch.on

                _ ->
                    Nothing
    in
    { on =
        unshown queue
            |> List.filterMap turnsTo
            |> List.reverse
            |> List.head
    , unsent = not (List.isEmpty (List.filterMap turnsTo (pending queue)))
    }


{-| The number of the newest SetSlots the snapshot does not show yet, and
whether any is still to be taken; Nothing for the former when there is none.
-}
settingSlots : Queue -> { slots : Maybe Int, unsent : Bool }
settingSlots queue =
    let
        setsTo : Change -> Maybe Int
        setsTo c =
            case c.action of
                SetSlots set ->
                    Just set.slots

                _ ->
                    Nothing
    in
    { slots =
        unshown queue
            |> List.filterMap setsTo
            |> List.reverse
            |> List.head
    , unsent = not (List.isEmpty (List.filterMap setsTo (pending queue)))
    }


{-| Takes a change event of the field of the slots that sent nothing: it ends
the refusal of a number, and a later refusal of one still to be taken is not
kept.
-}
followSlots : Queue -> Queue
followSlots (Queue queue) =
    let
        followed : Change -> Change
        followed c =
            case c.action of
                SetSlots set ->
                    { c | action = SetSlots { set | followed = True } }

                _ ->
                    c
    in
    Queue
        { queue
            | pending = List.map followed queue.pending
            , refusals = Refusals.endRefusal [] Change.OnSlots queue.refusals
        }


{-| Whether a Close of the session is pending, or taken and not yet shown by the
snapshot.
-}
closeAsked : String -> Queue -> Bool
closeAsked session queue =
    List.any (\c -> c.action == Close session) (unshown queue)


{-| Whether a Close of the session is one docket has not taken.
-}
closeUnsent : String -> Queue -> Bool
closeUnsent session queue =
    List.any (\c -> c.action == Close session) (pending queue)


{-| Whether a Rename of the session is one docket has not taken.
-}
renameUnsent : String -> Queue -> Bool
renameUnsent session queue =
    List.any
        (\c ->
            case c.action of
                Rename renamed ->
                    renamed.session == session

                _ ->
                    False
        )
        (pending queue)


{-| Takes the refused message of this change off the page.
-}
dropRefusedMessage : String -> Queue -> Queue
dropRefusedMessage id (Queue queue) =
    Queue { queue | refusedMessages = List.filter (\r -> r.change.id /= id) queue.refusedMessages }


{-| Moves the pending and the refused messages of a running session's former ids
to the id it has now. A moved one keeps its change id.
-}
follow : List Snapshot.Running -> Queue -> Queue
follow running (Queue queue) =
    let
        moved : Change -> Change
        moved c =
            case c.action of
                Message message ->
                    { c | action = Message { message | session = Snapshot.lineId running message.session } }

                _ ->
                    c
    in
    Queue
        { queue
            | pending = List.map moved queue.pending
            , refusedMessages = List.map (\r -> { r | change = moved r.change }) queue.refusedMessages
        }


{-| Whether a change docket took at this seq is one a snapshot at boardSeq does
not show yet. A removed stack's line stays on a snapshot at the seq of the
remove.
-}
stillUnshown : Int -> LandedChange -> Bool
stillUnshown boardSeq landed =
    landed.seq > boardSeq || ((Change.about landed.change.action).unshownAtItsSeq && landed.seq == boardSeq)


{-| Whether a change is still to be taken or to show on the snapshot. Until the
snapshot shows it, the next snapshot can still reshape a card, even with nothing
left to send.
-}
unsettled : Queue -> Bool
unsettled (Queue queue) =
    not (List.isEmpty queue.pending && List.isEmpty queue.landed)


{-| The cards of the session's Send that docket has not taken; Nothing when none
is pending.
-}
sending : String -> Queue -> Maybe (List String)
sending session queue =
    pending queue
        |> List.filterMap
            (\c ->
                case c.action of
                    Send send ->
                        if send.session == session then
                            Just send.cards

                        else
                            Nothing

                    _ ->
                        Nothing
            )
        |> List.head


enqueue : Change -> Queue -> ( Queue, Maybe Change )
enqueue added (Queue queue) =
    ( Queue { queue | pending = queue.pending ++ [ added ], refusals = Refusals.endRefusal [] (Change.OnCard added.card) queue.refusals }
    , if List.isEmpty queue.pending then
        Just added

      else
        Nothing
    )


{-| Takes back the newest change the queue holds, or else one on `boardUndo`'s
card. A newest change that is not in flight is removed; otherwise a take back is
queued. A Send that is waiting to be sent again is removed only if no attempt of
it has been made, as docket may have taken it; one that was attempted or taken
cannot be taken back, and it and the cards it took are passed over. A change
that Change.about marks NotUndone is never taken back, and nor is anything on
the cards a Remove took. Nothing when there is nothing to take back; otherwise
the card to move to (none for a removed Send), the queue and the change to send
now, if any.
-}
undo : String -> Maybe String -> (String -> Shown) -> Queue -> Maybe ( Maybe String, ( Queue, Maybe Change ) )
undo page boardUndo shownOn (Queue queue) =
    let
        all : List Change
        all =
            List.map .change queue.landed ++ queue.pending

        removed : List String
        removed =
            List.concatMap Change.removedCards all

        onRemoved : Change -> Bool
        onRemoved c =
            List.member c.card removed
                || (removedUntilTried c && List.all (\card -> List.member card removed) (Change.sentCards c))

        changes : List Change
        changes =
            List.filter (\c -> (Change.about c.action).undo /= Change.NotUndone && not (onRemoved c)) all

        boardCard : Maybe String
        boardCard =
            case boardUndo of
                Just card ->
                    if List.member card removed then
                        Nothing

                    else
                        boardUndo

                Nothing ->
                    Nothing

        takeBackOn : String -> ( Maybe String, ( Queue, Maybe Change ) )
        takeBackOn card =
            ( Just card, takeBack page card (shownOn card) (Queue queue) )
    in
    case List.head (List.reverse changes) of
        Just newest ->
            if isIdle newest (Queue queue) then
                Just
                    ( if removedUntilTried newest then
                        Nothing

                      else
                        Just newest.card
                    , ( remove newest (Queue queue), Nothing )
                    )

            else if removedUntilTried newest then
                cardPastSends boardCard changes
                    |> Maybe.map takeBackOn

            else
                Just (takeBackOn newest.card)

        Nothing ->
            Maybe.map takeBackOn boardCard


{-| Whether undo only removes the change, while no attempt at it was made.
-}
removedUntilTried : Change -> Bool
removedUntilTried c =
    (Change.about c.action).undo == Change.RemovedUntilTried


{-| The card of the newest change that no Send took, or else `boardUndo`'s card
when no Send took it.
-}
cardPastSends : Maybe String -> List Change -> Maybe String
cardPastSends boardUndo changes =
    let
        taken : List String
        taken =
            List.concatMap Change.sentCards changes

        untaken : String -> Bool
        untaken card =
            not (List.member card taken)
    in
    case List.reverse (List.filter (\c -> not (removedUntilTried c) && untaken c.card) changes) of
        newest :: _ ->
            Just newest.card

        [] ->
            boardUndo
                |> Maybe.andThen
                    (\card ->
                        if untaken card then
                            Just card

                        else
                            Nothing
                    )


{-| Whether the change is pending and can be removed: it is behind the head, or
is a head waiting to be sent again that is not a Send, whose lost reply may hide
that docket took it.
-}
isIdle : Change -> Queue -> Bool
isIdle newest (Queue queue) =
    case queue.pending of
        [] ->
            False

        head :: rest ->
            if head.id == newest.id then
                queue.phase /= Out && not (removedUntilTried head)

            else
                List.any (\c -> c.id == newest.id) rest


{-| Forgets the newest pending change. Without a head left, the wait ends too.
-}
remove : Change -> Queue -> Queue
remove newest (Queue queue) =
    let
        left : List Change
        left =
            without newest.id queue.pending

        removed : { made : Int, pending : List Change, landed : List LandedChange, past : List Change, refusals : Refusals, refusedMessages : List RefusedMessage, seen : Set String, stored : Set String, phase : Phase, failures : Int, paused : Bool }
        removed =
            { queue
                | pending = left
                , past = without newest.id queue.past
                , stored = Set.remove newest.id queue.stored
                , refusals = Refusals.endRefusal [] (Change.OnCard newest.card) queue.refusals
            }
    in
    if List.isEmpty left then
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
        beingTakenBack : Change -> Bool
        beingTakenBack c =
            List.any (\p -> p.action == TakeBack (Just c.id)) queue.pending

        own : Maybe Change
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
            Change.newChange page card (TakeBack (Maybe.map .id own)) { before = current, shows = Maybe.withDefault current (Maybe.map .before own) } queue.made
    in
    enqueue added (Queue { queue | made = made })


without : String -> List Change -> List Change
without id =
    List.filter (\c -> c.id /= id)


{-| Applies the reply to the attempt at the change with this id, on a page that
shows `board`. A refusal drops the Sends it leaves with no card; a refused
Send's or Close's reason is kept only while the snapshot holds its stack; a
stored change's refusal is held for placeRefusals, unless its kind's refusal
waits for no snapshot (Change.about). Nothing when that change is not the one
out; otherwise the queue, the change replied to and the next change to send, if
any.
-}
reply : String -> Reply -> Snapshot -> Queue -> Maybe ( Queue, Change, Maybe Change )
reply id outcome board (Queue queue) =
    case queue.pending of
        head :: rest ->
            if head.id /= id then
                Nothing

            else
                case outcome of
                    Failed ->
                        let
                            failures : Int
                            failures =
                                queue.failures + 1
                        in
                        Just ( Queue { queue | failures = failures, phase = Waiting (retryWait failures) }, head, Nothing )

                    Landed seq ->
                        let
                            landed : List LandedChange
                            landed =
                                if stillUnshown board.seq { seq = seq, change = head } then
                                    queue.landed ++ [ { seq = seq, change = head } ]

                                else
                                    queue.landed
                        in
                        Just (moveTo rest head (Queue { queue | landed = landed }))

                    Refused why ->
                        let
                            later : List Change
                            later =
                                rest
                                    |> List.filter (\c -> c.action /= TakeBack (Just head.id))
                                    |> List.map (unshow head)
                                    |> dropRefusedPick head
                                    |> List.filter (not << isSpent)

                            past : List Change
                            past =
                                without head.id queue.past
                                    |> List.map
                                        (\c ->
                                            if List.any (\l -> l.id == c.id) later then
                                                unshow head c

                                            else
                                                c
                                        )

                            refused : Queue
                            refused =
                                if Set.member head.id queue.stored && (Change.about head.action).refusalWaits then
                                    Queue { queue | past = past, refusals = Refusals.hold why head queue.refusals }

                                else
                                    showRefusal board why head (Queue { queue | past = past })
                        in
                        Just (moveTo later head refused)

        [] ->
            Nothing


{-| Keeps why the change was refused: a Message's with its text, any other's at
its place (Refusals.showRefusal).
-}
showRefusal : Snapshot -> String -> Change -> Queue -> Queue
showRefusal board why refused (Queue queue) =
    if Change.isMessage refused then
        let
            message : RefusedMessage
            message =
                { change = refused
                , why = why
                , batch = SessionMessages.highestBatch (List.concatMap .messages board.sessions)
                , after = queue.landed |> List.map .change |> List.filter Change.isMessage |> List.map .id
                , unplaced = Set.member refused.id queue.stored
                }
        in
        Queue { queue | refusedMessages = queue.refusedMessages ++ [ message ] }

    else
        let
            others : Queue
            others =
                Queue { queue | pending = without refused.id queue.pending }
        in
        Queue { queue | refusals = Refusals.showRefusal board (replacedIn others) why refused queue.refusals }


{-| Whether a change docket has not taken replaces one with this action.
-}
replacedIn : Queue -> Change.Action -> Bool
replacedIn queue action =
    case action of
        Rename renamed ->
            renameUnsent renamed.session queue

        SetSlots _ ->
            (settingSlots queue).unsent

        _ ->
            False


{-| Places the held refusals on this snapshot (Refusals.placeRefusals). Returns
the queue and the reasons of those it does not show, oldest first.
-}
placeRefusals : Snapshot -> Queue -> ( Queue, List String )
placeRefusals board (Queue queue) =
    let
        ( placed, gone ) =
            Refusals.placeRefusals (replacedIn (Queue queue)) board queue.refusals
    in
    ( Queue { queue | refusals = placed }, gone )


{-| A change made after a refused one on the same card, no longer showing the
refused one's state: the card shows what it did before that. A pick or park
keeps what it shows itself.
-}
unshow : Change -> Change -> Change
unshow refused later =
    let
        instead : Shown -> Shown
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


{-| The changes queued behind a refused one: after a refused pick, a Send no
longer takes the picked card, unless that card was picked again ahead of it.
-}
dropRefusedPick : Change -> List Change -> List Change
dropRefusedPick refused later =
    let
        step : Change -> ( Bool, List Change ) -> ( Bool, List Change )
        step next ( pickedAgain, done ) =
            if pickedAgain || (answers next && next.card == refused.card) then
                ( True, next :: done )

            else
                ( False, Change.withoutCard refused.card next :: done )
    in
    if answers refused then
        List.foldl step ( False, [] ) later
            |> Tuple.second
            |> List.reverse

    else
        later


{-| Whether the change gives its card an answer.
-}
answers : Change -> Bool
answers c =
    (Change.about c.action).answers


{-| Whether the change has no card left to take, and is then dropped.
-}
isSpent : Change -> Bool
isSpent c =
    case (Change.about c.action).takes of
        Just takes ->
            takes.goneWhenEmpty && List.isEmpty takes.cards

        Nothing ->
            False


{-| Puts the head behind and the rest in line, the first of them out.
-}
moveTo : List Change -> Change -> Queue -> ( Queue, Change, Maybe Change )
moveTo rest done (Queue queue) =
    let
        past : List Change
        past =
            case done.action of
                TakeBack (Just target) ->
                    without target queue.past

                _ ->
                    queue.past
    in
    ( Queue
        { queue
            | pending = rest
            , past = past
            , stored = Set.intersect queue.stored (Set.fromList (List.map .id rest))
            , phase = Out
            , failures = 0
        }
    , done
    , List.head rest
    )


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


{-| Forgets every landed change, as a whole snapshot shows them all, but those
of a kind that outlasts one (Change.about). Landed messages stay while a refused
message is unplaced, for boardShown to place it by.
-}
dropLanded : Queue -> Queue
dropLanded (Queue queue) =
    let
        kept : Change -> Bool
        kept c =
            (Change.about c.action).outlastsWholeBoard || (Change.isMessage c && List.any .unplaced queue.refusedMessages)
    in
    Queue { queue | landed = List.filter (.change >> kept) queue.landed }


{-| Forgets every landed change, as a whole snapshot from another log says
nothing of them, and the refusals that such a snapshot ends
(Refusals.forgetLog).
-}
forgetLog : Queue -> Queue
forgetLog (Queue queue) =
    Queue { queue | landed = [], refusals = Refusals.forgetLog queue.refusals }


{-| Forgets the landed changes this snapshot shows and the refusals this
snapshot ends (Refusals.boardShown). Notes which pending and landed messages it
shows, and places the unplaced refused messages.
-}
boardShown : Snapshot -> Queue -> Queue
boardShown board (Queue queue) =
    let
        landed : List LandedChange
        landed =
            List.filter (stillUnshown board.seq) queue.landed

        unsettledMessages : Set String
        unsettledMessages =
            (List.map .change landed ++ queue.pending)
                |> List.filter Change.isMessage
                |> List.map .id
                |> Set.fromList

        sent : List String
        sent =
            List.map (.change >> .id) queue.landed ++ List.map .id queue.pending
    in
    Queue
        { queue
            | landed = landed
            , refusedMessages = List.map (SessionMessages.placeRefused board sent) queue.refusedMessages
            , seen = Set.intersect unsettledMessages (Set.union queue.seen (SessionMessages.changesOn board))
            , refusals = Refusals.boardShown board queue.refusals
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
        Queue { fresh | made = queue.made, refusals = Refusals.withoutHeld queue.refusals, refusedMessages = queue.refusedMessages }

    else
        Queue queue


{-| Reads back what SavedChanges.encode wrote, also before it wrote stored
changes or refused messages. Refusals.decoder reads the refusals.
-}
decoder : Decoder Queue
decoder =
    Decode.map8
        (\made waiting landed past wait failures paused stored refused refusedMessages ->
            Queue
                { made = made
                , pending = waiting
                , landed = landed
                , past = past
                , refusals = refused
                , refusedMessages = refusedMessages
                , seen = Set.empty
                , stored = stored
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
        (Decode.field "pending" (Decode.list Change.changeDecoder))
        (Decode.field "landed" (Decode.list (Decode.map2 LandedChange (Decode.field "seq" Decode.int) (Decode.field "change" Change.changeDecoder))))
        (Decode.field "past" (Decode.list Change.changeDecoder))
        (Decode.field "wait" Decode.int)
        (Decode.field "failures" Decode.int)
        (Decode.field "paused" Decode.bool)
        (Decode.oneOf [ Decode.field "stored" (Decode.map Set.fromList (Decode.list Decode.string)), Decode.succeed Set.empty ])
        |> Decode.map2 (|>) Refusals.decoder
        |> Decode.map2 (|>) (Decode.oneOf [ Decode.field "refusedMessages" (Decode.list SessionMessages.refusedMessageDecoder), Decode.succeed [] ])
