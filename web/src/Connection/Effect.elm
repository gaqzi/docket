module Connection.Effect exposing (Effect(..), map, moveTo, requests)

{-| What handling a message asks to be done, as a value, which
CarryOut.carryOut does to the page and commandsOf turns into commands.

Every component of the page that has a module has an `update` of this shape:

    update : Context -> Msg -> State -> ( State, List (Effect Msg) )

`Context` is a record of what the component reads and does not own; `Msg` is
the component's, and `State` is the component's own state. A component that
reads nothing of the page takes no `Context`. A component with no state of its
own, as FeedSection, takes and gives no `State`.

Three give something else. `SnapshotReads.update` also gives a `Came`,
what the reply brought: NewSnapshot.elm acts on it, as it puts a new
snapshot in place. `ConnectionRecord.update` gives the record and the run a test
is then due for, and no effects: this module imports that one for `CheckEnded`,
so that one cannot import this. `HeldShift.update` gives its own state alone: it
never asks for anything to be done, and as a helper of the text boxes it does
not import this module.

-}

import Connection.ConnectionRecord as ConnectionRecord
import Connection.Requests as Requests
import Http
import Json.Encode as Encode
import Kit.Ports as Ports
import Kit.Scroll as Scroll
import State.Changes.Change as Change
import State.Changes.Start as Start
import State.Changes.UnsentReports as UnsentReports
import State.Snapshot.Backlog as Backlog
import Time


{-| What has nothing to do gives no effect, never `Do Cmd.none`: once mapped it
no longer equals `Cmd.none`, which the tests compare with.
-}
type Effect msg
    = Ask Requests.Request (Http.Response String -> msg)
    | CheckBoard -- the snapshot's check, timed by the clock before and after
    | TimeReply -- a good snapshot reply came: read the clock for when
    | CheckEnded { sent : Time.Posix, ended : Time.Posix } (Maybe ConnectionRecord.Outcome) -- a check ran, and how it failed
    | Do (Cmd ()) -- sends nothing back and no test looks into it: a focus, a port
    | Run (Cmd msg) -- a command whose answer is a message
    | Made Change.Draft -- the owner made this change
    | Acted -- the owner acted, and there is nothing to send
    | FollowSlots -- a change event of the field of the slots sent nothing
    | DropRefusedMessage String -- forget the refused message of this change
    | LeaveSession String -- take the owner's attention off this session's cards
    | TakeBack -- the owner's undo
    | EndPress -- end a press under way
    | ScrollTo Scroll.Target Scroll.Motion
    | SetPriority Backlog.Ref Int
    | StartOn Start.Selection -- open the start form on the ticked beads
    | StartWith { project : String, prompt : String } -- open the start form with this
    | SendStart Start.Pending -- send this start
    | BacklogTaken Int -- a read of the backlog was taken, with its seq
    | Say (Maybe String) -- what the page's notice holds from now on
    | StoreReports (List Encode.Value) -- operations on the stored reports, in order
    | Upload { id : String, request : Requests.Upload, files : List UnsentReports.Attachment } (UnsentReports.Reply -> msg) -- send a report
    | AskPush Encode.Value -- what the shell is asked of web push


map : (a -> msg) -> Effect a -> Effect msg
map toMsg effect =
    case effect of
        Ask request read ->
            Ask request (read >> toMsg)

        CheckBoard ->
            CheckBoard

        TimeReply ->
            TimeReply

        CheckEnded times failure ->
            CheckEnded times failure

        Do cmd ->
            Do cmd

        Run cmd ->
            Run (Cmd.map toMsg cmd)

        Made draft ->
            Made draft

        Acted ->
            Acted

        FollowSlots ->
            FollowSlots

        DropRefusedMessage change ->
            DropRefusedMessage change

        LeaveSession session ->
            LeaveSession session

        TakeBack ->
            TakeBack

        EndPress ->
            EndPress

        ScrollTo target motion ->
            ScrollTo target motion

        SetPriority bead priority ->
            SetPriority bead priority

        StartOn selection ->
            StartOn selection

        StartWith ready ->
            StartWith ready

        SendStart pending ->
            SendStart pending

        BacklogTaken seq ->
            BacklogTaken seq

        Say notice ->
            Say notice

        StoreReports operations ->
            StoreReports operations

        Upload upload reply ->
            Upload upload (reply >> toMsg)

        AskPush asked ->
            AskPush asked


{-| Scrolls the page for a move by a press or a key. It first stops a glide under
way, so that it does not run on while the page is measured.
-}
moveTo : Scroll.Target -> Scroll.Motion -> List (Effect msg)
moveTo target motion =
    [ Do (Ports.glide Nothing), ScrollTo target motion ]


{-| The requests of the asks, in order: what of the effects can be compared, as
comparing two functions stops the program.
-}
requests : List (Effect msg) -> List Requests.Request
requests =
    List.filterMap
        (\effect ->
            case effect of
                Ask request _ ->
                    Just request

                _ ->
                    Nothing
        )
