module State.Changes.SessionMessages exposing (MessageState(..), RefusedMessage, SessionMessage, changesOn, encodeRefusedMessage, highestBatch, messages, placeRefused, refusedMessageDecoder)

{-| The owner's messages to sessions that are not picked up, as the page shows
them, and the refused ones among them. UnsentChanges.contents gives what is
read here of the queue.
-}

import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Set exposing (Set)
import State.Changes.Change as Change exposing (Action(..), Change)
import State.Changes.Refusals as Refusals exposing (Refusals)
import State.Snapshot as Snapshot exposing (Snapshot)


{-| A message not picked up, as the page shows it. name and project are "" for
one the snapshot holds.
-}
type alias SessionMessage =
    { session : String
    , name : String
    , project : String
    , text : String
    , state : MessageState
    }


{-| Where a message is: docket holds it for a session that takes it, or that has
ended or was replaced, each with why the last Dismiss was refused; the page has
yet to send it; or docket refused it, with the change's id and the reason.
-}
type MessageState
    = NotPickedUp
    | EndedBefore (Maybe String)
    | ReplacedBefore (Maybe String)
    | MessageUnsent
    | MessageRefused String String


{-| A refused message and docket's reason, shown until it is dismissed. batch
and after keep its place among the messages docket took: the highest batch
number on the snapshot when it was refused, and the change ids of the messages
then landed that the snapshot did not show. A stored one is unplaced until the
next snapshot is shown, which sets its batch anew; a saved one counts as placed.
-}
type alias RefusedMessage =
    { change : Change
    , why : String
    , batch : Int
    , after : List String
    , unplaced : Bool
    }


{-| The messages not picked up, in the order they were sent: those the snapshot
holds, those docket took that it does not show yet, and the pending, with each
refused one in the place it was refused at. A pending or landed message that a
snapshot shows, or has shown, is not repeated. A Dismiss or a Remove of a
session hides what docket took for it before.
-}
messages :
    Snapshot
    ->
        { q
            | landed : List Change
            , pending : List Change
            , seen : Set String
            , refusedMessages : List RefusedMessage
            , refusals : Refusals
        }
    -> List SessionMessage
messages board queue =
    let
        changes : List Change
        changes =
            queue.landed ++ queue.pending

        shown : Set String
        shown =
            Set.union queue.seen (changesOn board)

        held : List PlacedMessage
        held =
            board.sessions
                |> List.filter (\s -> not (List.any (Change.dropsMessagesOf s.session) changes))
                |> List.concatMap
                    (\s ->
                        List.map
                            (\m ->
                                { batch = Just (batchNumber m)
                                , change = m.change
                                , message = { session = s.session, name = "", project = "", text = m.text, state = takenState board queue.refusals s.session }
                                }
                            )
                            s.messages
                    )
                |> List.sortBy (.batch >> Maybe.withDefault 0)

        landed : List PlacedMessage
        landed =
            queue.landed
                |> List.indexedMap
                    (\index l ->
                        case l.action of
                            Message m ->
                                if Set.member l.id shown || List.any (Change.dropsMessagesOf m.session) (List.drop (index + 1) changes) then
                                    Nothing

                                else
                                    Just { batch = Nothing, change = l.id, message = shownMessage (takenState board queue.refusals m.session) m }

                            _ ->
                                Nothing
                    )
                |> List.filterMap identity

        unsentOnes : List PlacedMessage
        unsentOnes =
            queue.pending
                |> List.filter (\c -> not (Set.member c.id shown))
                |> List.filterMap
                    (\c ->
                        messageOf MessageUnsent c
                            |> Maybe.map (\m -> { batch = Nothing, change = c.id, message = m })
                    )
    in
    withRefused queue.refusedMessages (held ++ landed ++ unsentOnes)


{-| A message with what places it among the refused ones: its batch number, when
the snapshot holds it, and its change id.
-}
type alias PlacedMessage =
    { batch : Maybe Int
    , change : String
    , message : SessionMessage
    }


{-| The messages with each refused one, oldest first, put behind those that
stood before it when it was refused.
-}
withRefused : List RefusedMessage -> List PlacedMessage -> List SessionMessage
withRefused refused placed =
    let
        place : RefusedMessage -> ( List SessionMessage, List PlacedMessage ) -> ( List SessionMessage, List PlacedMessage )
        place next ( done, left ) =
            let
                standsBefore : PlacedMessage -> Bool
                standsBefore p =
                    List.member p.change next.after
                        || (Maybe.map (\batch -> batch <= next.batch) p.batch |> Maybe.withDefault False)

                ( before, behind ) =
                    List.partition standsBefore left

                shownRefused : List SessionMessage
                shownRefused =
                    List.filterMap (messageOf (MessageRefused next.change.id next.why)) [ next.change ]
            in
            ( done ++ List.map .message before ++ shownRefused, behind )

        ( placedBefore, rest ) =
            List.foldl place ( [], placed ) refused
    in
    placedBefore ++ List.map .message rest


{-| The number in the message's batch id, such as 10 for b10.
-}
batchNumber : Snapshot.Message -> Int
batchNumber message =
    String.dropLeft 1 message.batch |> String.toInt |> Maybe.withDefault 0


{-| The highest batch number among the messages; 0 for none.
-}
highestBatch : List Snapshot.Message -> Int
highestBatch =
    List.map batchNumber >> List.maximum >> Maybe.withDefault 0


{-| An unplaced refused message, placed by this snapshot: behind the snapshot's
messages older than every one the page sent after it, whose change ids are among
these and not in its after. A placed one is unchanged.
-}
placeRefused : Snapshot -> List String -> RefusedMessage -> RefusedMessage
placeRefused board sent refused =
    if refused.unplaced then
        let
            onBoard : List Snapshot.Message
            onBoard =
                List.concatMap .messages board.sessions

            sentAfter : Set String
            sentAfter =
                Set.diff (Set.fromList sent) (Set.fromList refused.after)

            before : List Snapshot.Message
            before =
                case onBoard |> List.filter (\m -> Set.member m.change sentAfter) |> List.map batchNumber |> List.minimum of
                    Just lowest ->
                        List.filter (\m -> batchNumber m < lowest) onBoard

                    Nothing ->
                        onBoard
        in
        { refused | batch = highestBatch before, unplaced = False }

    else
        refused


{-| The change ids of the messages the snapshot holds.
-}
changesOn : Snapshot -> Set String
changesOn board =
    board.sessions
        |> List.concatMap .messages
        |> List.map .change
        |> Set.fromList


{-| The message of a Message change, in this state; none for any other change.
-}
messageOf : MessageState -> Change -> Maybe SessionMessage
messageOf state c =
    case c.action of
        Message message ->
            Just (shownMessage state message)

        _ ->
            Nothing


shownMessage : MessageState -> { session : String, name : String, project : String, text : String } -> SessionMessage
shownMessage state message =
    { session = message.session, name = message.name, project = message.project, text = message.text, state = state }


{-| The state of a message docket holds for the session.
-}
takenState : Snapshot -> Refusals -> String -> MessageState
takenState board refused session =
    if List.any (\r -> r.session == session && r.takesMessages) board.running then
        NotPickedUp

    else
        let
            why : Maybe String
            why =
                Refusals.why (Change.OnDismiss session) refused
        in
        if List.any (\s -> s.session == session && s.replacedBy /= Nothing) board.sessions then
            ReplacedBefore why

        else
            EndedBefore why


encodeRefusedMessage : RefusedMessage -> Encode.Value
encodeRefusedMessage refused =
    Encode.object
        [ ( "change", Change.encodeChange refused.change )
        , ( "why", Encode.string refused.why )
        , ( "batch", Encode.int refused.batch )
        , ( "after", Encode.list Encode.string refused.after )
        ]


{-| A refused message saved without its place has batch 0 and no after. A saved
one is placed.
-}
refusedMessageDecoder : Decoder RefusedMessage
refusedMessageDecoder =
    Decode.map5 RefusedMessage
        (Decode.field "change" Change.changeDecoder)
        (Decode.field "why" Decode.string)
        (Decode.oneOf [ Decode.field "batch" Decode.int, Decode.succeed 0 ])
        (Decode.oneOf [ Decode.field "after" (Decode.list Decode.string), Decode.succeed [] ])
        (Decode.succeed False)
