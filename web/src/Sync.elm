module Sync exposing (Action(..), Change, Mark, MessageState(..), Queue, RefusedRename, Removal, Reply(..), SessionMessage, Shown, boardShown, change, closeAsked, closeRefusal, closeTab, closeUnsent, counting, decoder, discardRestored, dismissMessages, dropLanded, dropRefusedMessage, empty, encode, feedRefusal, follow, forgetLog, fromStorage, marks, messages, newNames, notifyRefusal, notifying, placeRefusals, progress, readEntry, refusedRenames, removals, removeStack, rename, renameUnsent, reply, restored, retryWait, sendMessage, sendRefusal, sendStack, sending, sentence, switchRefusal, switchScheduler, switching, tick, toSend, turnNotifications, undo, unreadEntries, unsettled, withNewNames, writes)

{-| The owner's changes on their way to docket: sent one at a time, oldest
first, each until docket takes it or refuses it, and laid over the board
meanwhile. The pending ones are also kept in the page's storage, so that a
reloaded page sends them. Every function here is pure; the page sends and stores
what they return.
-}

import Board exposing (Board, Card, Status(..))
import Dict exposing (Dict)
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Push
import Set exposing (Set)


{-| How an attempt at a change ended: taken at a log seq (0 when docket named
none), refused with docket's reason, or not known to have arrived.
-}
type Reply
    = Landed Int
    | Refused String
    | Failed


{-| What a change does. TakeBack names the change of this page it undoes, when
it is one. Send sends a session's answers, those on the named cards. Notify
turns notifications on or off for the browser's subscription. SwitchScheduler
turns the scheduler on or off. Close closes the tab of the named session. Remove
takes a session, with its cards of that time, off the page; name is what the page called it then. Message sends a session the
owner's text; name and project are those the page showed it under. Dismiss drops
a session's messages not picked up. Rename gives a session the owner's name; old
and project are the name and the Work line's project the page showed it under,
the project "" for a stack. ReadEntry marks the feed's entry of that id read.
-}
type Action
    = Pick String
    | Typed String
    | Park
    | TakeBack (Maybe String)
    | Send { session : String, cards : List String }
    | Notify { on : Bool, device : Push.Subscription }
    | SwitchScheduler { on : Bool }
    | Close String
    | Remove { session : String, name : String, project : String, cards : List String, onWork : Bool }
    | Message { session : String, name : String, project : String, text : String }
    | Dismiss { session : String }
    | Rename { session : String, name : String, old : String, project : String }
    | ReadEntry String


{-| A rename docket refused: the name the owner typed, the one the page showed
before and the project of the Work line, with docket's reason.
-}
type alias RefusedRename =
    { session : String
    , typed : String
    , old : String
    , project : String
    , why : String
    }


{-| A message not picked up, as the page shows it. name and project are "" for
one the board holds.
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


{-| What a card shows of its state.
-}
type alias Shown =
    { status : Status
    , answer : String
    }


{-| One change to one card: what the card showed before it and shows with it.
A Send, a Notify, a SwitchScheduler, a Close, a Remove, a Message, a Dismiss,
a Rename or a ReadEntry names no card here, and shows nothing of its own.
-}
type alias Change =
    { id : String
    , card : String
    , action : Action
    , before : Shown
    , shows : Shown
    }


{-| A card as the page draws it while a change or a refusal is on it. It is
sending when the newest change not yet taken is a Send, and locked, so that it
takes no other change, while that Send is still to be taken or refused. A
paused queue locks nothing.
-}
type alias Mark =
    { card : Card
    , unsent : Bool
    , sending : Bool
    , locked : Bool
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


{-| A refused stored change and docket's reason, waiting for a board to say
where it shows.
-}
type alias HeldRefusal =
    { change : Change
    , why : String
    }


{-| A refused message and docket's reason, shown until it is dismissed. batch
and after keep its place among the messages docket took: the highest batch
number on the board when it was refused, and the change ids of the messages then
landed that the board did not show. A stored one is unplaced until the next board
is shown, which sets its batch anew; a saved one counts as placed.
-}
type alias RefusedMessage =
    { change : Change
    , why : String
    , batch : Int
    , after : List String
    , unplaced : Bool
    }


{-| A session the page shows as removed, in place of its stack or under its Work
line: whether docket has yet to take the
remove, why it was refused, and whether it was pressed on the Work tab.
-}
type alias Removal =
    { session : String
    , name : String
    , project : String
    , unsent : Bool
    , refused : Maybe String
    , onWork : Bool
    }


{-| A refused remove, at the seq of the board the page held then.
-}
type alias RefusedRemove =
    { name : String
    , project : String
    , why : String
    , seq : Int
    , onWork : Bool
    }


{-| pending is oldest first; landed holds the changes docket took that the
board does not show yet; past is every pick and park made since load whose take
back docket has not yet settled, newest first; sendRefusals holds by session
why its last Send was refused; closeRefusals likewise for its last Close and removeRefusals for its last Remove;
notifyRefusal is why the last Notify was refused and switchRefusal the last
SwitchScheduler; refusedMessages holds the
refused messages, oldest first, and dismissRefusals by session why its last
Dismiss was refused; renameRefusals by session its last Rename's refusal, until
the next one; stored names the pending changes an earlier load
of the page left in storage, and held their refusals not yet placed, oldest
first. seen names the pending and landed messages that a board has shown; it is
not saved. A paused queue was restored from a report and never sends its changes.
-}
type Queue
    = Queue
        { made : Int
        , pending : List Change
        , landed : List LandedChange
        , past : List Change
        , refusals : Dict String String
        , sendRefusals : Dict String String
        , closeRefusals : Dict String String
        , removeRefusals : Dict String RefusedRemove
        , notifyRefusal : Maybe String
        , switchRefusal : Maybe String
        , refusedMessages : List RefusedMessage
        , dismissRefusals : Dict String String
        , renameRefusals : Dict String RefusedRename
        , feedRefusals : Dict String String
        , seen : Set String
        , stored : Set String
        , held : List HeldRefusal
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
        , sendRefusals = Dict.empty
        , closeRefusals = Dict.empty
        , removeRefusals = Dict.empty
        , notifyRefusal = Nothing
        , switchRefusal = Nothing
        , refusedMessages = []
        , dismissRefusals = Dict.empty
        , renameRefusals = Dict.empty
        , feedRefusals = Dict.empty
        , seen = Set.empty
        , stored = Set.empty
        , held = []
        , phase = Out
        , failures = 0
        , paused = False
        }


{-| The queue of a page that finds this in storage: the changes of a JSON array,
oldest first, pending under their stored ids. An entry that is no change is
skipped, and a value that is no array holds none.
-}
fromStorage : String -> Queue
fromStorage text =
    let
        changes : List Change
        changes =
            Decode.decodeString (Decode.list Decode.value) text
                |> Result.withDefault []
                |> List.filterMap (Decode.decodeValue changeDecoder >> Result.toMaybe)

        (Queue fresh) =
            empty
    in
    Queue
        { fresh
            | pending = changes
            , past = List.reverse (List.filter isOwnChange changes)
            , stored = Set.fromList (List.map .id changes)
        }


{-| Whether the change is a pick or a park, which a take back can return from.
-}
isOwnChange : Change -> Bool
isOwnChange c =
    isPick c || c.action == Park


{-| What to write to storage when the queue goes from the first to the second:
`{"remove": id}` for a change no longer pending, `{"add": change}` for a new one
and `{"replace": change}` for one that changed. A paused queue never writes, and
counts as empty when the queue goes on from it.
-}
writes : Queue -> Queue -> List Encode.Value
writes (Queue before) (Queue after) =
    if after.paused then
        []

    else
        let
            byId : List Change -> Dict String Change
            byId changes =
                Dict.fromList (List.map (\c -> ( c.id, c )) changes)

            old : Dict String Change
            old =
                if before.paused then
                    Dict.empty

                else
                    byId before.pending

            new : Dict String Change
            new =
                byId after.pending

            removed : List Encode.Value
            removed =
                Dict.keys (Dict.diff old new)
                    |> List.map (\id -> Encode.object [ ( "remove", Encode.string id ) ])

            written : Change -> Maybe Encode.Value
            written c =
                case Dict.get c.id old of
                    Nothing ->
                        Just (Encode.object [ ( "add", encodeChange c ) ])

                    Just held ->
                        if held == c then
                            Nothing

                        else
                            Just (Encode.object [ ( "replace", encodeChange c ) ])
        in
        removed ++ List.filterMap written after.pending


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


{-| Adds the owner's change to a card that shows `current`; returns the queue
and the change to send now, if any.
-}
change : String -> String -> Action -> Shown -> Queue -> ( Queue, Maybe Change )
change page card action current (Queue queue) =
    let
        shows : Shown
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

                Send _ ->
                    current

                Notify _ ->
                    current

                SwitchScheduler _ ->
                    current

                Close _ ->
                    current

                Remove _ ->
                    current

                Message _ ->
                    current

                Dismiss _ ->
                    current

                Rename _ ->
                    current

                ReadEntry _ ->
                    current

        ( made, added ) =
            newChange page card action { before = current, shows = shows } queue.made
    in
    enqueue added (Queue { queue | made = made, past = added :: queue.past })


{-| Adds the owner's Send of a session's answers on these cards, and forgets why
its last one was refused; returns the queue and the change to send now, if any.
-}
sendStack : String -> String -> List String -> Queue -> ( Queue, Maybe Change )
sendStack page session cards (Queue queue) =
    let
        unused : Shown
        unused =
            { status = Open, answer = "" }

        ( made, added ) =
            newChange page "" (Send { session = session, cards = cards }) { before = unused, shows = unused } queue.made
    in
    enqueue added (Queue { queue | made = made, sendRefusals = Dict.remove session queue.sendRefusals })


{-| Adds the owner's turning of notifications on or off, and forgets why the
last one was refused; returns the queue and the change to send now, if any.
-}
turnNotifications : String -> Bool -> Push.Subscription -> Queue -> ( Queue, Maybe Change )
turnNotifications page on device (Queue queue) =
    let
        unused : Shown
        unused =
            { status = Open, answer = "" }

        ( made, added ) =
            newChange page "" (Notify { on = on, device = device }) { before = unused, shows = unused } queue.made
    in
    enqueue added (Queue { queue | made = made, notifyRefusal = Nothing })


{-| Whether the newest Notify the board does not show yet turns notifications
on; Nothing when there is none.
-}
notifying : Queue -> Maybe Bool
notifying (Queue queue) =
    (List.map .change queue.landed ++ queue.pending)
        |> List.filterMap
            (\c ->
                case c.action of
                    Notify notify ->
                        Just notify.on

                    _ ->
                        Nothing
            )
        |> List.reverse
        |> List.head


{-| Why the last Notify was refused, if it was.
-}
notifyRefusal : Queue -> Maybe String
notifyRefusal (Queue queue) =
    queue.notifyRefusal


{-| Adds the owner's switching of the scheduler on or off, and forgets why the
last switch was refused; returns the queue and the change to send now, if any.
-}
switchScheduler : String -> Bool -> Queue -> ( Queue, Maybe Change )
switchScheduler page on (Queue queue) =
    let
        unused : Shown
        unused =
            { status = Open, answer = "" }

        ( made, added ) =
            newChange page "" (SwitchScheduler { on = on }) { before = unused, shows = unused } queue.made
    in
    enqueue added (Queue { queue | made = made, switchRefusal = Nothing })


{-| What the newest SwitchScheduler the board does not show yet turns the
scheduler to, and whether any switch is still to be taken; Nothing for the
former when there is none.
-}
switching : Queue -> { on : Maybe Bool, unsent : Bool }
switching (Queue queue) =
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
        (List.map .change queue.landed ++ queue.pending)
            |> List.filterMap turnsTo
            |> List.reverse
            |> List.head
    , unsent = List.any isSwitch queue.pending
    }


{-| Why the last SwitchScheduler was refused, if it was.
-}
switchRefusal : Queue -> Maybe String
switchRefusal (Queue queue) =
    queue.switchRefusal


isSwitch : Change -> Bool
isSwitch c =
    case c.action of
        SwitchScheduler _ ->
            True

        _ ->
            False


isNotify : Change -> Bool
isNotify c =
    case c.action of
        Notify _ ->
            True

        _ ->
            False


{-| Adds the owner's closing of a session's tab, and forgets why its last one
was refused; returns the queue and the change to send now, if any. Nothing
while the session's Close is already asked.
-}
closeTab : String -> String -> Queue -> Maybe ( Queue, Maybe Change )
closeTab page session (Queue queue) =
    if closeAsked session (Queue queue) then
        Nothing

    else
        let
            unused : Shown
            unused =
                { status = Open, answer = "" }

            ( made, added ) =
                newChange page "" (Close session) { before = unused, shows = unused } queue.made
        in
        Just (enqueue added (Queue { queue | made = made, closeRefusals = Dict.remove session queue.closeRefusals }))


{-| Whether a Close of the session is pending, or taken and not yet shown by the
board.
-}
closeAsked : String -> Queue -> Bool
closeAsked session (Queue queue) =
    closeUnsent session (Queue queue)
        || List.any (\l -> l.change.action == Close session) queue.landed


{-| Whether a Close of the session is one docket has not taken.
-}
closeUnsent : String -> Queue -> Bool
closeUnsent session (Queue queue) =
    List.any (\c -> c.action == Close session) queue.pending


{-| Why the session's last Close was refused, if it was.
-}
closeRefusal : String -> Queue -> Maybe String
closeRefusal session (Queue queue) =
    Dict.get session queue.closeRefusals


isClose : Change -> Bool
isClose c =
    case c.action of
        Close _ ->
            True

        _ ->
            False


{-| Adds the owner's removing of a session, and forgets why a remove was refused
under any id on its line; returns the queue and the change to send now, if any.
-}
removeStack : String -> List Board.Running -> { session : String, name : String, project : String, cards : List String, onWork : Bool } -> Queue -> ( Queue, Maybe Change )
removeStack page running removed (Queue queue) =
    let
        unused : Shown
        unused =
            { status = Open, answer = "" }

        ( made, added ) =
            newChange page "" (Remove removed) { before = unused, shows = unused } queue.made

        otherLine : String -> a -> Bool
        otherLine id _ =
            Board.lineId running id /= Board.lineId running removed.session
    in
    enqueue added (Queue { queue | made = made, removeRefusals = Dict.filter otherLine queue.removeRefusals })


{-| Adds the owner's message to a session; returns the queue and the change to
send now, if any.
-}
sendMessage : String -> { session : String, name : String, project : String, text : String } -> Queue -> ( Queue, Maybe Change )
sendMessage page message (Queue queue) =
    let
        unused : Shown
        unused =
            { status = Open, answer = "" }

        ( made, added ) =
            newChange page "" (Message message) { before = unused, shows = unused } queue.made
    in
    enqueue added (Queue { queue | made = made })


{-| Adds the owner's dismissing of a session's messages, and forgets why its last
one was refused; returns the queue and the change to send now, if any.
-}
dismissMessages : String -> String -> Queue -> ( Queue, Maybe Change )
dismissMessages page session (Queue queue) =
    let
        unused : Shown
        unused =
            { status = Open, answer = "" }

        ( made, added ) =
            newChange page "" (Dismiss { session = session }) { before = unused, shows = unused } queue.made
    in
    enqueue added (Queue { queue | made = made, dismissRefusals = Dict.remove session queue.dismissRefusals })


{-| Adds the owner's renaming of a session, and forgets why its last one was
refused; returns the queue and the change to send now, if any.
-}
rename : String -> { session : String, name : String, old : String, project : String } -> Queue -> ( Queue, Maybe Change )
rename page renamed (Queue queue) =
    let
        unused : Shown
        unused =
            { status = Open, answer = "" }

        ( made, added ) =
            newChange page "" (Rename renamed) { before = unused, shows = unused } queue.made
    in
    enqueue added (Queue { queue | made = made, renameRefusals = Dict.remove renamed.session queue.renameRefusals })


{-| By session, the last name the owner gave it that the board does not show
yet.
-}
newNames : Queue -> Dict String String
newNames (Queue queue) =
    (List.map .change queue.landed ++ queue.pending)
        |> List.filterMap
            (\c ->
                case c.action of
                    Rename renamed ->
                        Just ( renamed.session, renamed.name )

                    _ ->
                        Nothing
            )
        |> Dict.fromList


{-| The board with its sessions called what newNames gives them.
-}
withNewNames : Queue -> Board -> Board
withNewNames queue board =
    let
        names : Dict String String
        names =
            newNames queue

        nameOf : String -> String -> String
        nameOf session before =
            Maybe.withDefault before (Dict.get session names)
    in
    if Dict.isEmpty names then
        board

    else
        { board
            | running = List.map (\r -> { r | name = nameOf r.session r.name }) board.running
            , sessions = List.map (\s -> { s | name = Maybe.map Just (Dict.get s.session names) |> Maybe.withDefault s.name }) board.sessions
            , units = List.map (\u -> { u | sessionName = nameOf (Board.lineId board.running u.session) u.sessionName }) board.units
        }


{-| Whether a Rename of the session is one docket has not taken.
-}
renameUnsent : String -> Queue -> Bool
renameUnsent session (Queue queue) =
    List.any
        (\c ->
            case c.action of
                Rename renamed ->
                    renamed.session == session

                _ ->
                    False
        )
        queue.pending


refusedRenames : Queue -> List RefusedRename
refusedRenames (Queue queue) =
    Dict.values queue.renameRefusals


isRename : Change -> Bool
isRename c =
    case c.action of
        Rename _ ->
            True

        _ ->
            False


{-| Adds the owner's marking of a feed entry read, and forgets why the last one
of it was refused; returns the queue and the change to send now, if any.
-}
readEntry : String -> String -> Queue -> ( Queue, Maybe Change )
readEntry page entry (Queue queue) =
    let
        unused : Shown
        unused =
            { status = Open, answer = "" }

        ( made, added ) =
            newChange page "" (ReadEntry entry) { before = unused, shows = unused } queue.made
    in
    enqueue added (Queue { queue | made = made, feedRefusals = Dict.remove entry queue.feedRefusals })


{-| The entries the page shows as unread: those of the board without one whose
ReadEntry is pending, or taken and not yet passed by the board, or was refused as
docket no longer had it.
-}
unreadEntries : List Board.Entry -> Queue -> List Board.Entry
unreadEntries entries (Queue queue) =
    let
        changes : List Change
        changes =
            List.map .change queue.landed ++ queue.pending

        isUnread : Board.Entry -> Bool
        isUnread entry =
            not (List.any (\c -> c.action == ReadEntry entry.id) changes)
                && (Dict.get entry.id queue.feedRefusals /= Just (unknownEntry entry.id))
    in
    List.filter isUnread entries


{-| Why the last ReadEntry of the entry was refused, if it was.
-}
feedRefusal : String -> Queue -> Maybe String
feedRefusal entry (Queue queue) =
    Dict.get entry queue.feedRefusals


{-| Docket's reason for refusing to mark read an entry it does not hold.
-}
unknownEntry : String -> String
unknownEntry entry =
    "unknown entry " ++ entry


isReadEntry : Change -> Bool
isReadEntry c =
    case c.action of
        ReadEntry _ ->
            True

        _ ->
            False


{-| Takes the refused message of this change off the page.
-}
dropRefusedMessage : String -> Queue -> Queue
dropRefusedMessage id (Queue queue) =
    Queue { queue | refusedMessages = List.filter (\r -> r.change.id /= id) queue.refusedMessages }


{-| Moves the pending and the refused messages of a running session's former ids
to the id it has now. A moved one keeps its change id.
-}
follow : List Board.Running -> Queue -> Queue
follow running (Queue queue) =
    let
        moved : Change -> Change
        moved c =
            case c.action of
                Message message ->
                    { c | action = Message { message | session = Board.lineId running message.session } }

                _ ->
                    c
    in
    Queue
        { queue
            | pending = List.map moved queue.pending
            , refusedMessages = List.map (\r -> { r | change = moved r.change }) queue.refusedMessages
        }


{-| The messages not picked up, in the order they were sent: those the board
holds, those docket took that it does not show yet, and the pending, with each
refused one in the place it was refused at. A pending or landed message that a
board shows, or has shown, is not repeated. A Dismiss or a Remove of a session
hides what docket took for it before.
-}
messages : Board -> Queue -> List SessionMessage
messages board (Queue queue) =
    let
        changes : List Change
        changes =
            List.map .change queue.landed ++ queue.pending

        shown : Set String
        shown =
            Set.union queue.seen (changesOn board)

        held : List PlacedMessage
        held =
            board.sessions
                |> List.filter (\s -> not (List.any (dropsMessagesOf s.session) changes))
                |> List.concatMap
                    (\s ->
                        List.map
                            (\m ->
                                { batch = Just (batchNumber m)
                                , change = m.change
                                , message = { session = s.session, name = "", project = "", text = m.text, state = takenState board queue.dismissRefusals s.session }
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
                        case l.change.action of
                            Message m ->
                                if Set.member l.change.id shown || List.any (dropsMessagesOf m.session) (List.drop (index + 1) changes) then
                                    Nothing

                                else
                                    Just { batch = Nothing, change = l.change.id, message = shownMessage (takenState board queue.dismissRefusals m.session) m }

                            _ ->
                                Nothing
                    )
                |> List.filterMap identity

        pending : List PlacedMessage
        pending =
            queue.pending
                |> List.filter (\c -> not (Set.member c.id shown))
                |> List.filterMap
                    (\c ->
                        messageOf MessageUnsent c
                            |> Maybe.map (\m -> { batch = Nothing, change = c.id, message = m })
                    )
    in
    withRefused queue.refusedMessages (held ++ landed ++ pending)


{-| A message with what places it among the refused ones: its batch number, when
the board holds it, and its change id.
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
batchNumber : Board.Message -> Int
batchNumber message =
    String.dropLeft 1 message.batch |> String.toInt |> Maybe.withDefault 0


{-| The highest batch number among the messages; 0 for none.
-}
highestBatch : List Board.Message -> Int
highestBatch =
    List.map batchNumber >> List.maximum >> Maybe.withDefault 0


{-| An unplaced refused message, placed by this board: behind the board's messages
older than every one the page sent after it, whose change ids are among these and
not in its after. A placed one is unchanged.
-}
placeRefused : Board -> List String -> RefusedMessage -> RefusedMessage
placeRefused board sent refused =
    if refused.unplaced then
        let
            onBoard : List Board.Message
            onBoard =
                List.concatMap .messages board.sessions

            sentAfter : Set String
            sentAfter =
                Set.diff (Set.fromList sent) (Set.fromList refused.after)

            before : List Board.Message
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


{-| The change ids of the messages the board holds.
-}
changesOn : Board -> Set String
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
takenState : Board -> Dict String String -> String -> MessageState
takenState board dismissRefusals session =
    if List.any (\r -> r.session == session && r.takesMessages) board.running then
        NotPickedUp

    else
        let
            why : Maybe String
            why =
                Dict.get session dismissRefusals
        in
        if List.any (\s -> s.session == session && s.replacedBy /= Nothing) board.sessions then
            ReplacedBefore why

        else
            EndedBefore why


{-| Whether docket drops the session's messages on taking the change.
-}
dropsMessagesOf : String -> Change -> Bool
dropsMessagesOf session c =
    case c.action of
        Dismiss dismissed ->
            dismissed.session == session

        Remove removed ->
            removed.session == session

        _ ->
            False


isMessage : Change -> Bool
isMessage c =
    case c.action of
        Message _ ->
            True

        _ ->
            False


isDismiss : Change -> Bool
isDismiss c =
    case c.action of
        Dismiss _ ->
            True

        _ ->
            False


{-| The name, or the session's id for a remove refused before names were kept.
-}
nameOr : String -> String -> String
nameOr session name =
    if name == "" then
        session

    else
        name


{-| The stacks that show as removed on this board: those of a Remove that is
pending, or taken and not yet passed by the board, and those of a refused one. A
taken Remove shows none while the board holds a card of the session that is
neither sent, withdrawn nor named by the Remove.
-}
removals : Board -> Queue -> List Removal
removals board (Queue queue) =
    let
        removal : Bool -> Change -> Maybe Removal
        removal unsent c =
            case c.action of
                Remove removed ->
                    Just { session = removed.session, name = removed.name, project = removed.project, unsent = unsent, refused = Nothing, onWork = removed.onWork }

                _ ->
                    Nothing

        named : List String
        named =
            List.concatMap (.change >> removedCards) queue.landed

        hasUnnamed : Removal -> Bool
        hasUnnamed r =
            board.sessions
                |> List.filter (\s -> s.session == r.session)
                |> List.concatMap liveCards
                |> List.any (\c -> not (List.member c.id named))

        asked : List Removal
        asked =
            (List.filterMap (.change >> removal False) queue.landed
                |> List.filter (not << hasUnnamed)
            )
                ++ List.filterMap (removal True) queue.pending

        refused : List Removal
        refused =
            Dict.toList queue.removeRefusals
                |> List.filter (\( session, _ ) -> not (List.any (\r -> r.session == session) asked))
                |> List.map (\( session, r ) -> { session = session, name = nameOr session r.name, project = r.project, unsent = False, refused = Just r.why, onWork = r.onWork })
    in
    asked ++ refused


isRemove : Change -> Bool
isRemove c =
    case c.action of
        Remove _ ->
            True

        _ ->
            False


{-| The cards a Remove takes; none for any other change.
-}
removedCards : Change -> List String
removedCards c =
    case c.action of
        Remove removed ->
            removed.cards

        _ ->
            []


{-| Whether a change docket took at this seq is one a board at boardSeq does not
show yet. A removed stack's line stays on a board at the seq of the remove.
-}
stillUnshown : Int -> LandedChange -> Bool
stillUnshown boardSeq landed =
    landed.seq > boardSeq || (isRemove landed.change && landed.seq == boardSeq)


{-| Whether a change is still to be taken or to show on the board. Until the
board shows it, the next board can still reshape a card, even with nothing left
to send.
-}
unsettled : Queue -> Bool
unsettled (Queue queue) =
    not (List.isEmpty queue.pending && List.isEmpty queue.landed)


{-| The cards of the session's Send that docket has not taken; Nothing when none
is pending.
-}
sending : String -> Queue -> Maybe (List String)
sending session (Queue queue) =
    queue.pending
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


{-| Why the session's last Send was refused, if it was.
-}
sendRefusal : String -> Queue -> Maybe String
sendRefusal session (Queue queue) =
    Dict.get session queue.sendRefusals


isSend : Change -> Bool
isSend c =
    case c.action of
        Send _ ->
            True

        _ ->
            False


{-| The cards a Send takes; none for any other change.
-}
sentCards : Change -> List String
sentCards c =
    case c.action of
        Send send ->
            send.cards

        _ ->
            []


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


{-| Takes back the newest change the queue holds, or else one on `boardUndo`'s
card. A newest change that is not in flight is removed; otherwise a take back is
queued. A Send that is waiting to be sent again is removed only if no attempt of
it has been made, as docket may have taken it; one that was attempted or taken
cannot be taken back, and it and the cards it took are passed over. A Notify,
a SwitchScheduler, a Close, a Remove, a Message, a Dismiss, a Rename or a
ReadEntry is never taken back, and nor is
anything on the cards a Remove took. Nothing when there is nothing to take back; otherwise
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
            List.concatMap removedCards all

        onRemoved : Change -> Bool
        onRemoved c =
            List.member c.card removed
                || (isSend c && List.all (\card -> List.member card removed) (sentCards c))

        changes : List Change
        changes =
            List.filter (\c -> not (isNotify c || isSwitch c || isClose c || isRemove c || isMessage c || isDismiss c || isRename c || isReadEntry c || onRemoved c)) all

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
                    ( if isSend newest then
                        Nothing

                      else
                        Just newest.card
                    , ( remove newest (Queue queue), Nothing )
                    )

            else if isSend newest then
                cardPastSends boardCard changes
                    |> Maybe.map takeBackOn

            else
                Just (takeBackOn newest.card)

        Nothing ->
            Maybe.map takeBackOn boardCard


{-| The card of the newest change that no Send took, or else `boardUndo`'s card
when no Send took it.
-}
cardPastSends : Maybe String -> List Change -> Maybe String
cardPastSends boardUndo changes =
    let
        taken : List String
        taken =
            List.concatMap sentCards changes

        untaken : String -> Bool
        untaken card =
            not (List.member card taken)
    in
    case List.reverse (List.filter (\c -> not (isSend c) && untaken c.card) changes) of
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
                queue.phase /= Out && not (isSend head)

            else
                List.any (\c -> c.id == newest.id) rest


{-| Forgets the newest pending change. Without a head left, the wait ends too.
-}
remove : Change -> Queue -> Queue
remove newest (Queue queue) =
    let
        pending : List Change
        pending =
            without newest.id queue.pending

        removed : { made : Int, pending : List Change, landed : List LandedChange, past : List Change, refusals : Dict String String, sendRefusals : Dict String String, closeRefusals : Dict String String, removeRefusals : Dict String RefusedRemove, notifyRefusal : Maybe String, switchRefusal : Maybe String, refusedMessages : List RefusedMessage, dismissRefusals : Dict String String, renameRefusals : Dict String RefusedRename, feedRefusals : Dict String String, seen : Set String, stored : Set String, held : List HeldRefusal, phase : Phase, failures : Int, paused : Bool }
        removed =
            { queue
                | pending = pending
                , past = without newest.id queue.past
                , stored = Set.remove newest.id queue.stored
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
            newChange page card (TakeBack (Maybe.map .id own)) { before = current, shows = Maybe.withDefault current (Maybe.map .before own) } queue.made
    in
    enqueue added (Queue { queue | made = made })


without : String -> List Change -> List Change
without id =
    List.filter (\c -> c.id /= id)


{-| Applies the reply to the attempt at the change with this id, on a page that
shows `board`. A refusal drops the Sends it leaves with no card; a refused
Send's or Close's reason is kept only while the board holds its stack; a stored change's
refusal is held for placeRefusals, unless it is a Remove's, a Message's, a
Dismiss's, a Rename's or a ReadEntry's. Nothing when that
change is not the one out; otherwise the queue, the change replied to and the
next change to send, if any.
-}
reply : String -> Reply -> Board -> Queue -> Maybe ( Queue, Change, Maybe Change )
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
                                    |> List.filter (not << isEmptySend)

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
                                -- A removed stack's line, a session's messages
                                -- and a refused rename's line stand without the
                                -- board, and a feed entry's refusal is kept by its
                                -- id, so their refusals wait for none.
                                if Set.member head.id queue.stored && not (isRemove head || isMessage head || isDismiss head || isRename head || isReadEntry head) then
                                    Queue { queue | past = past, held = queue.held ++ [ { change = head, why = why } ] }

                                else
                                    showRefusal board why head (Queue { queue | past = past })
                        in
                        Just (moveTo later head refused)

        [] ->
            Nothing


{-| Keeps why the change was refused: on its card, for a Send or a Close by its
stack while the board holds that stack, for a Notify or a SwitchScheduler on
its own, for a Remove on the line in its stack's place, for a Message with its text, for a Dismiss on
its session's messages, or for a Rename by its session's name, unless a newer
rename of the session waits.
-}
showRefusal : Board -> String -> Change -> Queue -> Queue
showRefusal board why refused (Queue queue) =
    case refused.action of
        Send send ->
            if List.member send.session (stacksOn board) then
                Queue { queue | sendRefusals = Dict.insert send.session why queue.sendRefusals }

            else
                Queue queue

        Notify _ ->
            Queue { queue | notifyRefusal = Just why }

        SwitchScheduler _ ->
            Queue { queue | switchRefusal = Just why }

        Remove removed ->
            Queue { queue | removeRefusals = Dict.insert removed.session { name = removed.name, project = removed.project, why = why, seq = board.seq, onWork = removed.onWork } queue.removeRefusals }

        Close session ->
            if List.member session (closeRefusalSessions board) then
                Queue { queue | closeRefusals = Dict.insert session why queue.closeRefusals }

            else
                Queue queue

        Message _ ->
            let
                message : RefusedMessage
                message =
                    { change = refused
                    , why = why
                    , batch = highestBatch (List.concatMap .messages board.sessions)
                    , after = queue.landed |> List.map .change |> List.filter isMessage |> List.map .id
                    , unplaced = Set.member refused.id queue.stored
                    }
            in
            Queue { queue | refusedMessages = queue.refusedMessages ++ [ message ] }

        Dismiss dismissed ->
            Queue { queue | dismissRefusals = Dict.insert dismissed.session why queue.dismissRefusals }

        Rename renamed ->
            if renameUnsent renamed.session (Queue { queue | pending = without refused.id queue.pending }) then
                Queue queue

            else
                Queue { queue | renameRefusals = Dict.insert renamed.session { session = renamed.session, typed = renamed.name, old = renamed.old, project = renamed.project, why = why } queue.renameRefusals }

        ReadEntry entry ->
            Queue { queue | feedRefusals = Dict.insert entry why queue.feedRefusals }

        _ ->
            Queue { queue | refusals = Dict.insert refused.card why queue.refusals }


{-| Places the held refusals on this board: one whose card or stack it shows is
kept there. Returns the queue and the reasons of the others, oldest first.
-}
placeRefusals : Board -> Queue -> ( Queue, List String )
placeRefusals board (Queue queue) =
    let
        ( shown, gone ) =
            List.partition (.change >> isOnBoard board) queue.held
    in
    ( List.foldl (\h -> showRefusal board h.why h.change) (Queue { queue | held = [] }) shown
    , List.map .why gone
    )


isOnBoard : Board -> Change -> Bool
isOnBoard board c =
    case c.action of
        Send send ->
            List.member send.session (stacksOn board)

        Notify _ ->
            True

        SwitchScheduler _ ->
            True

        Close session ->
            List.member session (closeRefusalSessions board)

        _ ->
            List.member c.card (liveCardIds board)


liveCardIds : Board -> List String
liveCardIds board =
    List.concatMap liveCards board.sessions |> List.map .id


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
            if pickedAgain || (isPick next && next.card == refused.card) then
                ( True, next :: done )

            else
                ( False, withoutCard refused.card next :: done )
    in
    if isPick refused then
        List.foldl step ( False, [] ) later
            |> Tuple.second
            |> List.reverse

    else
        later


isPick : Change -> Bool
isPick c =
    case c.action of
        Pick _ ->
            True

        Typed _ ->
            True

        _ ->
            False


{-| A Send that no longer takes the card; any other change as it is.
-}
withoutCard : String -> Change -> Change
withoutCard card c =
    case c.action of
        Send send ->
            { c | action = Send { send | cards = List.filter ((/=) card) send.cards } }

        _ ->
            c


isEmptySend : Change -> Bool
isEmptySend c =
    case c.action of
        Send send ->
            List.isEmpty send.cards

        _ ->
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


{-| Forgets every landed change but the Removes, Renames and ReadEntries, as a
whole board shows them all; a removed stack's line, and a read entry, wait for a
board past their seq, and a new name for one at its seq. Landed messages stay
while a refused message is unplaced, for boardShown to place it by.
-}
dropLanded : Queue -> Queue
dropLanded (Queue queue) =
    let
        kept : Change -> Bool
        kept c =
            isRemove c || isRename c || isReadEntry c || (isMessage c && List.any .unplaced queue.refusedMessages)
    in
    Queue { queue | landed = List.filter (.change >> kept) queue.landed }


{-| Forgets every landed change, refused Remove and refused Dismiss, as a whole
board from another log says nothing of them.
-}
forgetLog : Queue -> Queue
forgetLog (Queue queue) =
    Queue { queue | landed = [], removeRefusals = Dict.empty, dismissRefusals = Dict.empty }


{-| Forgets the landed changes this board shows, the refusals of cards and
stacks it no longer holds, a refused Remove whose session a later board holds
with a card under its id or its current one, and a refused Dismiss whose session
it holds with no message. Notes which pending and landed messages it shows, and
places the unplaced refused messages.
-}
boardShown : Board -> Queue -> Queue
boardShown board (Queue queue) =
    let
        cards : List String
        cards =
            liveCardIds board

        stacks : List String
        stacks =
            stacksOn board

        refusable : List String
        refusable =
            closeRefusalSessions board

        holdsStack : String -> Bool
        holdsStack session =
            List.member session stacks || List.member (Board.lineId board.running session) stacks

        landed : List LandedChange
        landed =
            List.filter (stillUnshown board.seq) queue.landed

        unsettledMessages : Set String
        unsettledMessages =
            (List.map .change landed ++ queue.pending)
                |> List.filter isMessage
                |> List.map .id
                |> Set.fromList

        sent : List String
        sent =
            List.map (.change >> .id) queue.landed ++ List.map .id queue.pending
    in
    Queue
        { queue
            | landed = landed
            , refusedMessages = List.map (placeRefused board sent) queue.refusedMessages
            , seen = Set.intersect unsettledMessages (Set.union queue.seen (changesOn board))
            , removeRefusals = Dict.filter (\session r -> not (board.seq > r.seq && holdsStack session)) queue.removeRefusals
            , refusals = Dict.filter (\card _ -> List.member card cards) queue.refusals
            , sendRefusals = Dict.filter (\session _ -> List.member session stacks) queue.sendRefusals
            , closeRefusals = Dict.filter (\session _ -> List.member session refusable) queue.closeRefusals
            , feedRefusals = Dict.filter (\id _ -> List.any (\e -> e.id == id) board.feed) queue.feedRefusals
            , dismissRefusals = Dict.filter (\session _ -> List.any (\s -> s.session == session && not (List.isEmpty s.messages)) board.sessions) queue.dismissRefusals
        }


{-| The sessions whose stack the board holds: those with a thread.
-}
stacksOn : Board -> List String
stacksOn board =
    board.sessions
        |> List.filter Board.hasThreads
        |> List.map .session


{-| The sessions for which the page keeps why a close was refused: those of
stacksOn, and those docket started, whose Work line shows it without a card.
-}
closeRefusalSessions : Board -> List String
closeRefusalSessions board =
    stacksOn board
        ++ (board.sessions |> List.filter (\s -> s.firstPrompt /= Nothing) |> List.map .session)


liveCards : { a | cards : List Card } -> List Card
liveCards session =
    List.filter (not << Board.isGone) session.cards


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
        Queue { fresh | made = queue.made, refusals = queue.refusals, sendRefusals = queue.sendRefusals, closeRefusals = queue.closeRefusals, removeRefusals = queue.removeRefusals, notifyRefusal = queue.notifyRefusal, switchRefusal = queue.switchRefusal, refusedMessages = queue.refusedMessages, dismissRefusals = queue.dismissRefusals, renameRefusals = queue.renameRefusals, feedRefusals = queue.feedRefusals }

    else
        Queue queue


{-| How many changes are not yet taken, and the seconds until the next attempt
while one waits.
-}
progress : Queue -> { count : Int, wait : Maybe Int }
progress (Queue queue) =
    { count = List.length queue.pending
    , wait =
        case queue.phase of
            Out ->
                Nothing

            Waiting seconds ->
                Just seconds
    }


{-| The line for this many changes not yet taken, waiting this long; Nothing
when there is none.
-}
sentence : { count : Int, wait : Maybe Int } -> Maybe String
sentence unsent =
    case unsent.count of
        0 ->
            Nothing

        count ->
            let
                changes : String
                changes =
                    if count == 1 then
                        "1 change"

                    else
                        String.fromInt count ++ " changes"
            in
            case unsent.wait of
                Nothing ->
                    Just ("Sending " ++ changes ++ "…")

                Just seconds ->
                    let
                        waits : String
                        waits =
                            if count == 1 then
                                " waits"

                            else
                                " wait"
                    in
                    Just ("No connection: " ++ changes ++ waits ++ " to send. Retrying in " ++ String.fromInt seconds ++ " s.")


{-| The marks of the cards that have a change or a refusal on them, by card id.
The newest change of a card wins; a card that left the board keeps its state. A
card a landed Send took shows as sent, and one a landed Remove named as
withdrawn. A card that follows one of the cards drawn otherwise than held
quotes it as drawn, and is marked for that.
-}
marks : List Card -> Queue -> Dict String Mark
marks cards (Queue queue) =
    let
        changes : List Change
        changes =
            List.map .change queue.landed ++ queue.pending

        shows : Dict String Shown
        shows =
            changes
                |> List.filter (not << isSend)
                |> List.map (\c -> ( c.card, c.shows ))
                |> Dict.fromList

        sent : List String
        sent =
            List.concatMap (.change >> sentCards) queue.landed

        removed : List String
        removed =
            List.concatMap (.change >> removedCards) queue.landed

        unsent : Dict String Bool
        unsent =
            queue.pending
                |> List.concatMap
                    (\c ->
                        if isSend c then
                            List.map (\card -> ( card, True )) (sentCards c)

                        else
                            [ ( c.card, False ) ]
                    )
                |> Dict.fromList

        drawn : Card -> Card
        drawn card =
            let
                shown : Card
                shown =
                    Maybe.withDefault card (Maybe.map (laidOver card) (Dict.get card.id shows))
            in
            if List.member card.id sent && not (Board.isGone shown) then
                { shown | status = Sent }

            else if List.member card.id removed && not (Board.isGone shown) then
                { shown | status = Withdrawn }

            else
                shown

        held : Dict String Card
        held =
            Dict.fromList (List.map (\card -> ( card.id, card )) cards)

        requoted : Card -> Maybe Board.Quote
        requoted card =
            card.follows
                |> Maybe.andThen (\quote -> Dict.get quote.card held)
                |> Maybe.andThen
                    (\followed ->
                        let
                            now : Card
                            now =
                                drawn followed
                        in
                        if now == followed then
                            Nothing

                        else
                            Just (quoteOf now)
                    )

        markOf : Card -> Maybe ( String, Mark )
        markOf card =
            let
                sendingCard : Bool
                sendingCard =
                    Dict.get card.id unsent == Just True

                quote : Maybe Board.Quote
                quote =
                    requoted card

                shownCard : Card
                shownCard =
                    drawn card

                mark : Mark
                mark =
                    { card =
                        case quote of
                            Just _ ->
                                { shownCard | follows = quote }

                            Nothing ->
                                shownCard
                    , unsent = Dict.member card.id unsent
                    , sending = sendingCard
                    , locked = sendingCard && not queue.paused
                    , refused = Dict.get card.id queue.refusals
                    }
            in
            if Dict.member card.id shows || List.member card.id sent || List.member card.id removed || mark.unsent || mark.refused /= Nothing || quote /= Nothing then
                Just ( card.id, mark )

            else
                Nothing
    in
    if List.isEmpty changes && Dict.isEmpty queue.refusals then
        Dict.empty

    else
        Dict.fromList (List.filterMap markOf cards)


{-| What a follow-up quotes of the card.
-}
quoteOf : Card -> Board.Quote
quoteOf card =
    { card = card.id
    , question = card.question
    , answer =
        if card.status == Answered || card.status == Sent then
            card.answer

        else
            ""
    }


laidOver : Card -> Shown -> Card
laidOver card shown =
    if Board.isGone card then
        card

    else
        { card | status = shown.status, answer = shown.answer }


{-| The queue with the keys of every Notify's device blank, for a report; what
goes to storage keeps them.
-}
withoutKeys : Queue -> Queue
withoutKeys (Queue queue) =
    let
        blank : Change -> Change
        blank c =
            case c.action of
                Notify notify ->
                    { c | action = Notify { notify | device = Push.withoutKeys notify.device } }

                _ ->
                    c
    in
    Queue
        { queue
            | pending = List.map blank queue.pending
            , landed = List.map (\landed -> { landed | change = blank landed.change }) queue.landed
            , held = List.map (\held -> { held | change = blank held.change }) queue.held
        }


{-| The queue as a report keeps it; Nothing when it is empty.
-}
encode : Queue -> Maybe Encode.Value
encode whole =
    let
        (Queue queue) =
            withoutKeys whole
    in
    if Queue queue == empty then
        Nothing

    else
        Just
            (Encode.object
                ([ ( "made", Encode.int queue.made )
                 , ( "pending", Encode.list encodeChange queue.pending )
                 , ( "landed", Encode.list encodeLanded queue.landed )
                 , ( "past", Encode.list encodeChange queue.past )
                 , ( "refusals", Encode.dict identity Encode.string queue.refusals )
                 , ( "sendRefusals", Encode.dict identity Encode.string queue.sendRefusals )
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
                    ++ encodeStored queue.stored queue.held
                    ++ (queue.notifyRefusal |> Maybe.map (\why -> [ ( "notifyRefusal", Encode.string why ) ]) |> Maybe.withDefault [])
                    ++ (queue.switchRefusal |> Maybe.map (\why -> [ ( "switchRefusal", Encode.string why ) ]) |> Maybe.withDefault [])
                    ++ (if Dict.isEmpty queue.closeRefusals then
                            []

                        else
                            [ ( "closeRefusals", Encode.dict identity Encode.string queue.closeRefusals ) ]
                       )
                    ++ (if Dict.isEmpty queue.removeRefusals then
                            []

                        else
                            [ ( "removeRefusals", Encode.dict identity encodeRefusedRemove queue.removeRefusals ) ]
                       )
                    ++ (if List.isEmpty queue.refusedMessages then
                            []

                        else
                            [ ( "refusedMessages", Encode.list encodeRefusedMessage queue.refusedMessages ) ]
                       )
                    ++ (if Dict.isEmpty queue.dismissRefusals then
                            []

                        else
                            [ ( "dismissRefusals", Encode.dict identity Encode.string queue.dismissRefusals ) ]
                       )
                    ++ (if Dict.isEmpty queue.renameRefusals then
                            []

                        else
                            [ ( "renameRefusals", Encode.dict identity encodeRefusedRename queue.renameRefusals ) ]
                       )
                    ++ (if Dict.isEmpty queue.feedRefusals then
                            []

                        else
                            [ ( "feedRefusals", Encode.dict identity Encode.string queue.feedRefusals ) ]
                       )
                )
            )


encodeRefusedRename : RefusedRename -> Encode.Value
encodeRefusedRename refused =
    Encode.object
        [ ( "session", Encode.string refused.session )
        , ( "typed", Encode.string refused.typed )
        , ( "old", Encode.string refused.old )
        , ( "project", Encode.string refused.project )
        , ( "why", Encode.string refused.why )
        ]


refusedRenameDecoder : Decoder RefusedRename
refusedRenameDecoder =
    Decode.map5 RefusedRename
        (Decode.field "session" Decode.string)
        (Decode.field "typed" Decode.string)
        (Decode.field "old" Decode.string)
        (Decode.field "project" Decode.string)
        (Decode.field "why" Decode.string)


encodeRefusedRemove : RefusedRemove -> Encode.Value
encodeRefusedRemove refused =
    Encode.object
        [ ( "name", Encode.string refused.name )
        , ( "project", Encode.string refused.project )
        , ( "why", Encode.string refused.why )
        , ( "seq", Encode.int refused.seq )
        , ( "onWork", Encode.bool refused.onWork )
        ]


refusedRemoveDecoder : Decoder RefusedRemove
refusedRemoveDecoder =
    Decode.map5 RefusedRemove
        -- "" on a queue saved before names
        (Decode.oneOf [ Decode.field "name" Decode.string, Decode.succeed "" ])
        (Decode.field "project" Decode.string)
        (Decode.field "why" Decode.string)
        (Decode.field "seq" Decode.int)
        onWorkDecoder


{-| False for a remove stored before it said where it was pressed.
-}
onWorkDecoder : Decoder Bool
onWorkDecoder =
    Decode.oneOf [ Decode.field "onWork" Decode.bool, Decode.succeed False ]


{-| What a queue keeps of stored changes; nothing for a page that found none.
-}
encodeStored : Set String -> List HeldRefusal -> List ( String, Encode.Value )
encodeStored stored held =
    List.filterMap identity
        [ if Set.isEmpty stored then
            Nothing

          else
            Just ( "stored", Encode.set Encode.string stored )
        , if List.isEmpty held then
            Nothing

          else
            Just ( "held", Encode.list encodeHeld held )
        ]


encodeHeld : HeldRefusal -> Encode.Value
encodeHeld held =
    Encode.object [ ( "change", encodeChange held.change ), ( "why", Encode.string held.why ) ]


encodeRefusedMessage : RefusedMessage -> Encode.Value
encodeRefusedMessage refused =
    Encode.object
        [ ( "change", encodeChange refused.change )
        , ( "why", Encode.string refused.why )
        , ( "batch", Encode.int refused.batch )
        , ( "after", Encode.list Encode.string refused.after )
        ]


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

            Send send ->
                [ ( "type", Encode.string "send" ), ( "session", Encode.string send.session ), ( "cards", Encode.list Encode.string send.cards ) ]

            Notify notify ->
                [ ( "type", Encode.string "notify" ), ( "on", Encode.bool notify.on ), ( "device", Push.encodeSubscription notify.device ) ]

            SwitchScheduler switch ->
                [ ( "type", Encode.string "switchScheduler" ), ( "on", Encode.bool switch.on ) ]

            Close session ->
                [ ( "type", Encode.string "close" ), ( "session", Encode.string session ) ]

            Remove removed ->
                [ ( "type", Encode.string "remove" ), ( "session", Encode.string removed.session ), ( "name", Encode.string removed.name ), ( "project", Encode.string removed.project ), ( "cards", Encode.list Encode.string removed.cards ), ( "onWork", Encode.bool removed.onWork ) ]

            Message message ->
                [ ( "type", Encode.string "message" ), ( "session", Encode.string message.session ), ( "name", Encode.string message.name ), ( "project", Encode.string message.project ), ( "text", Encode.string message.text ) ]

            Dismiss dismissed ->
                [ ( "type", Encode.string "dismiss" ), ( "session", Encode.string dismissed.session ) ]

            Rename renamed ->
                [ ( "type", Encode.string "rename" ), ( "session", Encode.string renamed.session ), ( "name", Encode.string renamed.name ), ( "old", Encode.string renamed.old ), ( "project", Encode.string renamed.project ) ]

            ReadEntry entry ->
                [ ( "type", Encode.string "readEntry" ), ( "entry", Encode.string entry ) ]
        )


encodeShown : Shown -> Encode.Value
encodeShown shown =
    Encode.object [ ( "status", Board.encodeStatus shown.status ), ( "answer", Encode.string shown.answer ) ]


{-| Reads back what encode wrote, also before it wrote send refusals, stored
changes, a Notify's refusal, close refusals, remove refusals, refused messages,
refused Dismisses, a SwitchScheduler's refusal, refused renames or refused
ReadEntries.
-}
decoder : Decoder Queue
decoder =
    Decode.map8
        (\made pending landed past refusals wait failures paused sendRefusals stored held refusedNotify closeRefusals removeRefusals refusedMessages dismissRefusals refusedSwitch renameRefusals feedRefusals ->
            Queue
                { made = made
                , pending = pending
                , landed = landed
                , past = past
                , refusals = refusals
                , sendRefusals = sendRefusals
                , closeRefusals = closeRefusals
                , removeRefusals = removeRefusals
                , notifyRefusal = refusedNotify
                , switchRefusal = refusedSwitch
                , refusedMessages = refusedMessages
                , dismissRefusals = dismissRefusals
                , renameRefusals = renameRefusals
                , feedRefusals = feedRefusals
                , seen = Set.empty
                , stored = stored
                , held = held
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
        |> Decode.map2 (|>) (Decode.oneOf [ Decode.field "sendRefusals" (Decode.dict Decode.string), Decode.succeed Dict.empty ])
        |> Decode.map2 (|>) (Decode.oneOf [ Decode.field "stored" (Decode.map Set.fromList (Decode.list Decode.string)), Decode.succeed Set.empty ])
        |> Decode.map2 (|>) (Decode.oneOf [ Decode.field "held" (Decode.list heldDecoder), Decode.succeed [] ])
        |> Decode.map2 (|>) (Decode.maybe (Decode.field "notifyRefusal" Decode.string))
        |> Decode.map2 (|>) (Decode.oneOf [ Decode.field "closeRefusals" (Decode.dict Decode.string), Decode.succeed Dict.empty ])
        |> Decode.map2 (|>) (Decode.oneOf [ Decode.field "removeRefusals" (Decode.dict refusedRemoveDecoder), Decode.succeed Dict.empty ])
        |> Decode.map2 (|>) (Decode.oneOf [ Decode.field "refusedMessages" (Decode.list refusedMessageDecoder), Decode.succeed [] ])
        |> Decode.map2 (|>) (Decode.oneOf [ Decode.field "dismissRefusals" (Decode.dict Decode.string), Decode.succeed Dict.empty ])
        |> Decode.map2 (|>) (Decode.maybe (Decode.field "switchRefusal" Decode.string))
        |> Decode.map2 (|>) (Decode.oneOf [ Decode.field "renameRefusals" (Decode.dict refusedRenameDecoder), Decode.succeed Dict.empty ])
        |> Decode.map2 (|>) (Decode.oneOf [ Decode.field "feedRefusals" (Decode.dict Decode.string), Decode.succeed Dict.empty ])


heldDecoder : Decoder HeldRefusal
heldDecoder =
    Decode.map2 HeldRefusal
        (Decode.field "change" changeDecoder)
        (Decode.field "why" Decode.string)


{-| A refused message saved without its place has batch 0 and no after. A saved
one is placed.
-}
refusedMessageDecoder : Decoder RefusedMessage
refusedMessageDecoder =
    Decode.map5 RefusedMessage
        (Decode.field "change" changeDecoder)
        (Decode.field "why" Decode.string)
        (Decode.oneOf [ Decode.field "batch" Decode.int, Decode.succeed 0 ])
        (Decode.oneOf [ Decode.field "after" (Decode.list Decode.string), Decode.succeed [] ])
        (Decode.succeed False)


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

                    "send" ->
                        Decode.map2 (\session cards -> Send { session = session, cards = cards })
                            (Decode.field "session" Decode.string)
                            (Decode.field "cards" (Decode.list Decode.string))

                    "notify" ->
                        Decode.map2 (\on device -> Notify { on = on, device = device })
                            (Decode.field "on" Decode.bool)
                            (Decode.field "device" Push.subscriptionDecoder)

                    "switchScheduler" ->
                        Decode.map (\on -> SwitchScheduler { on = on }) (Decode.field "on" Decode.bool)

                    "close" ->
                        Decode.map Close (Decode.field "session" Decode.string)

                    "remove" ->
                        Decode.map5 (\session heading project cards onWork -> Remove { session = session, name = heading, project = project, cards = cards, onWork = onWork })
                            (Decode.field "session" Decode.string)
                            -- a change stored before names calls the session by its id
                            (Decode.oneOf [ Decode.field "name" Decode.string, Decode.field "session" Decode.string ])
                            (Decode.field "project" Decode.string)
                            (Decode.field "cards" (Decode.list Decode.string))
                            onWorkDecoder

                    "message" ->
                        Decode.map4 (\session heading project text -> Message { session = session, name = heading, project = project, text = text })
                            (Decode.field "session" Decode.string)
                            (Decode.field "name" Decode.string)
                            (Decode.field "project" Decode.string)
                            (Decode.field "text" Decode.string)

                    "dismiss" ->
                        Decode.map (\session -> Dismiss { session = session })
                            (Decode.field "session" Decode.string)

                    "rename" ->
                        Decode.map4 (\session called old project -> Rename { session = session, name = called, old = old, project = project })
                            (Decode.field "session" Decode.string)
                            (Decode.field "name" Decode.string)
                            (Decode.field "old" Decode.string)
                            (Decode.field "project" Decode.string)

                    "readEntry" ->
                        Decode.map ReadEntry (Decode.field "entry" Decode.string)

                    _ ->
                        Decode.fail ("unknown change action " ++ name)
            )


shownDecoder : Decoder Shown
shownDecoder =
    Decode.map2 Shown
        (Decode.field "status" Board.statusDecoder)
        (Decode.field "answer" Decode.string)
