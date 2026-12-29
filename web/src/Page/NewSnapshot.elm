module Page.NewSnapshot exposing (snapshotReadsStep)

{-| What a new snapshot from docket, or a change to it, does to the components.
How a snapshot is asked for and read is in SnapshotReads.elm.
-}

import Connection.Effect as Effect exposing (Effect(..))
import Connection.SnapshotReads as SnapshotReads
import Page.BeadTitles as BeadTitles
import Page.Page as Page exposing (Model, Msg(..), beadTitlesStep, threadsContext, titlesContext)
import Page.SendingChanges as SendingChanges
import Process
import Sessions.LastMessages as LastMessages
import Sessions.Removing as Removing
import State.Changes.ShownSnapshot exposing (markCards)
import State.Changes.UnsentChanges as UnsentChanges
import State.Snapshot exposing (Snapshot)
import Task
import Threads.LostThread as LostThread
import Threads.Threads as Threads
import Work.WorkSection as WorkSection


{-| Hands the snapshot reads their message, and acts on what came.
-}
snapshotReadsStep : SnapshotReads.Msg -> Model -> ( Model, List (Effect Msg) )
snapshotReadsStep snapshotMsg model =
    let
        ( read, effects, came ) =
            SnapshotReads.update { pageBuild = model.pageBuild, restoring = model.restoring /= Nothing } snapshotMsg model

        ( taken, acting ) =
            takeReplyAndAsk came read
    in
    ( taken, acting ++ List.map (Effect.map SnapshotReadsMsg) effects )


{-| Takes what a snapshot reply brought into the page, and asks for the next
source's title.
-}
takeReplyAndAsk : SnapshotReads.Came -> Model -> ( Model, List (Effect Msg) )
takeReplyAndAsk came model =
    case came of
        SnapshotReads.NoBoard ->
            ( model, [] )

        SnapshotReads.NothingNew ->
            askAfterReply model ( model, [] )

        SnapshotReads.SameBoard ->
            askAfterReply model ( SendingChanges.noteHeldRefusals { model | sync = UnsentChanges.dropLanded model.sync }, [] )

        SnapshotReads.Whole { board, tag, otherLog } ->
            let
                held : Model
                held =
                    { model
                        | sync =
                            if otherLog then
                                UnsentChanges.forgetLog model.sync

                            else
                                UnsentChanges.dropLanded model.sync
                    }
            in
            askAfterReply model (showBoard tag board (dropFocus (Threads.dropMissingFocus board) held))

        SnapshotReads.Merged { changes, board, tag } ->
            askAfterReply model (showBoard tag board (dropFocus (Threads.dropRemovedFocus changes model.board) model))


{-| Asks for the next source's title, and starts the wait of a lost thread the
reply opened, given the page before the reply was taken in.
-}
askAfterReply : Model -> ( Model, List (Effect Msg) ) -> ( Model, List (Effect Msg) )
askAfterReply before ( taken, scrolls ) =
    let
        ( asked, asks ) =
            beadTitlesStep (BeadTitles.askNext (titlesContext taken)) taken

        waits : List (Effect Msg)
        waits =
            case ( before.lost, taken.lost ) of
                ( Nothing, Just lost ) ->
                    [ Run (Process.sleep LostThread.escapeIgnoredFor |> Task.perform (\() -> LostThreadMsg (LostThread.LostThreadEscapable lost.card))) ]

                _ ->
                    []
    in
    ( asked, asks ++ waits ++ scrolls )


{-| Puts the snapshot on the page, which ends the wait of a scroll pending on
it, unless the scroll waits for a send whose cards are still on the page. The
marks are brought up to the snapshot before it is laid out, so that a card they
no longer hide takes its place in the same pass as the snapshot's new cards, not
after them.
-}
showBoard : Maybe String -> Snapshot -> Model -> ( Model, List (Effect Msg) )
showBoard tag board model =
    let
        sync : UnsentChanges.Queue
        sync =
            UnsentChanges.follow board.running (UnsentChanges.boardShown board model.sync)

        followed : Model
        followed =
            { model | workSection = WorkSection.followBoard board model.workSection, threads = Threads.stillWaiting board model.threads }

        shown : Model
        shown =
            dropFocus (Threads.dropGoneFocus board) (Page.withThreads Threads.orderDrawn (markCards (SendingChanges.noteHeldRefusals { followed | sync = sync, board = board, boardTag = tag, openMessages = LastMessages.stillIdle board model.openMessages, removing = Removing.stillHeld model.board board model.removing })))

        ( threads, scrolls ) =
            Threads.endScrollWait (threadsContext shown) shown.threads
    in
    ( { shown | threads = threads }, scrolls )


{-| Takes the owner's attention off a card that goes, and opens the dialog of a
lost thread when it was typed in.
-}
dropFocus : (Threads.State -> ( Threads.State, Maybe { sent : Bool } )) -> Model -> Model
dropFocus drop model =
    case drop model.threads of
        ( threads, Just { sent } ) ->
            { model
                | threads = threads
                , lost = LostThread.whenGone sent { board = model.board, typing = model.threads.typing, typed = model.threads.typed, lost = model.lost }
            }

        ( threads, Nothing ) ->
            { model | threads = threads }
