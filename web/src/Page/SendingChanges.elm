module Page.SendingChanges exposing (asksFor, attempt, choosePriority, noteHeldRefusals, priorityAsk, secondGone, storingFirst, takeReply, toSend, withQueue, writesAfter)

{-| How the owner's changes on the page, the priorities and the starts are
queued, stored, sent, sent again and answered. What a queue holds is in
UnsentChanges, UnsentPriorities and Start.
-}

import Backlog.BacklogSection as BacklogSection
import Connection.Effect as Effect exposing (Effect(..))
import Connection.Requests as Requests
import Json.Encode as Encode
import Kit.Ports as Ports
import Page.Page exposing (Model, Msg(..))
import Reports.Reporter as Reporter
import Sessions.StartForm as StartForm exposing (withForm)
import State.Changes.Change as Change
import State.Changes.SavedChanges as SavedChanges
import State.Changes.Start as Start
import State.Changes.UnsentChanges as UnsentChanges
import State.Changes.UnsentPriorities as UnsentPriorities
import State.Snapshot.Backlog as Backlog
import Threads.Threads as Threads


{-| The writes that take storage from one model's two queues of changes to the
other's.
-}
queueWrites : Model -> Model -> List Encode.Value
queueWrites before after =
    SavedChanges.writes before.sync after.sync ++ UnsentPriorities.writes before.priorities after.priorities


unsentWrites : Model -> Model -> List Encode.Value
unsentWrites before after =
    queueWrites before after ++ Start.writes before.start.form after.start.form


{-| The writes to the storage of what is not yet sent that the message causes.
-}
writesAfter : Msg -> Model -> Model -> List Encode.Value
writesAfter msg =
    case msg of
        -- The report's start state replaces the page's, which says nothing
        -- about what this browser has yet to send.
        ReportLoaded _ ->
            queueWrites

        -- Another tab may have stored a refusal this one does not know of.
        BacklogSectionMsg (BacklogSection.SlotsSet _ _) ->
            \before after -> unsentWrites before after ++ [ SavedChanges.slotsRefusalRemoval ]

        _ ->
            unsentWrites


{-| The command with the writes to storage ahead of it; with none, the command
itself.
-}
storingFirst : List Encode.Value -> Cmd Msg -> Cmd Msg
storingFirst writes cmd =
    if List.isEmpty writes then
        cmd

    else
        Cmd.batch (List.map Ports.storeUnsent writes ++ [ cmd ])


{-| Places held refusals on the page's snapshot; notes why the rest did not
apply.
-}
noteHeldRefusals : Model -> Model
noteHeldRefusals model =
    let
        ( queue, gone ) =
            UnsentChanges.placeRefusals model.board model.sync

        add : String -> Maybe String -> Maybe String
        add why notice =
            Just (Maybe.withDefault "" (Maybe.map (\said -> said ++ " · ") notice) ++ "Not applied: " ++ why)
    in
    { model | sync = queue, notice = List.foldl add model.notice gone }


{-| The queue with the owner's choice of a priority for the bead, and the change
to send now; unchanged when the backlog does not list the bead or it shows that
priority.
-}
choosePriority : Model -> Backlog.Ref -> Int -> ( UnsentPriorities.Queue, Maybe UnsentPriorities.Change )
choosePriority model bead priority =
    let
        shown : Maybe Int
        shown =
            BacklogSection.priorityOf model.priorities model.backlogSection bead
    in
    if shown == Nothing || shown == Just priority then
        ( model.priorities, Nothing )

    else
        UnsentPriorities.choose model.page bead priority model.priorities


{-| Takes docket's answer to the attempt under this id, at a start or else at a
change of the queue.
-}
takeReply : String -> Change.Reply -> Model -> ( Model, List (Effect Msg) )
takeReply id reply model =
    case Start.reply id reply model.start.form of
        Just form ->
            ( { model
                | start = withForm form model.start
                , backlogSection = BacklogSection.untickStarted (Start.confirmed id reply model.start.form) model.backlogSection
              }
            , asksFor SendStart (Start.toSend form)
                ++ (if StartForm.needsProjects reply form then
                        [ Effect.map StartFormMsg (StartForm.askProjects model.page) ]

                    else
                        []
                   )
            )

        Nothing ->
            takeChangeReply id reply model


{-| Takes docket's answer to a change of the queue.
-}
takeChangeReply : String -> Change.Reply -> Model -> ( Model, List (Effect Msg) )
takeChangeReply id reply model =
    case UnsentChanges.reply id reply model.board model.sync of
        Just ( queue, replied, next ) ->
            let
                answered : Model
                answered =
                    { model
                        | sync = queue
                        , threads = Threads.keepRefusedTyping reply replied model.threads
                        , backlogSection = BacklogSection.holdBackRefusal reply replied.action model.backlogSection
                    }
            in
            -- Before the first snapshot nothing says what is on it.
            ( if model.board.seq > 0 then
                noteHeldRefusals answered

              else
                answered
            , if reply == Change.Failed then
                []

              else
                asksFor (changeAsk model.page) next ++ [ CheckBoard ]
            )

        Nothing ->
            let
                ( priorities, next ) =
                    UnsentPriorities.reply id reply (Maybe.withDefault 0 (Maybe.map .seq model.backlogSection.backlog)) model.priorities
                        |> Maybe.withDefault ( model.priorities, Nothing )
            in
            ( { model | priorities = priorities }, asksFor (priorityAsk model.page) next )


{-| Counts a second off every wait, the reporter's among them, and sends what
has none left.
-}
secondGone : Model -> ( Model, List (Effect Msg) )
secondGone model =
    let
        ( reporter, reportEffects ) =
            Reporter.secondGone model.reporter

        ( sync, change ) =
            UnsentChanges.tick model.sync

        ( priorities, priority ) =
            UnsentPriorities.tick model.priorities

        ( form, pending ) =
            Start.tick model.start.form
    in
    ( { model | reporter = reporter, sync = sync, priorities = priorities, start = withForm form model.start }
    , asksFor (changeAsk model.page) change
        ++ asksFor (priorityAsk model.page) priority
        ++ asksFor SendStart pending
        ++ List.map (Effect.map ReporterMsg) reportEffects
    )


{-| What sends the next of each queue of changes.
-}
toSend : Model -> List (Effect Msg)
toSend model =
    asksFor (changeAsk model.page) (UnsentChanges.toSend model.sync)
        ++ asksFor (priorityAsk model.page) (UnsentPriorities.toSend model.priorities)
        ++ asksFor (StartForm.startAsk attempt model.page) (Start.toSend model.start.form)


{-| The effect that sends what is next; none when nothing is.
-}
asksFor : (a -> Effect Msg) -> Maybe a -> List (Effect Msg)
asksFor ask next =
    next |> Maybe.map (ask >> List.singleton) |> Maybe.withDefault []


{-| One attempt at what goes under this id, whose reply is told by it.
-}
attempt : String -> Requests.Request -> Effect Msg
attempt id request =
    Ask request (Requests.changeResult >> ChangeReplied id)


changeAsk : String -> Change.Change -> Effect Msg
changeAsk page change =
    attempt change.id (Requests.changeRequest page change)


priorityAsk : String -> UnsentPriorities.Change -> Effect Msg
priorityAsk page change =
    attempt change.id (Requests.priorityRequest page change.id { project = change.project, id = change.bead } change.priority)


{-| The page with this queue, and what sends the change that is next.
-}
withQueue : Model -> ( UnsentChanges.Queue, Maybe Change.Change ) -> ( Model, List (Effect Msg) )
withQueue model ( sync, next ) =
    ( { model | sync = sync }, asksFor (changeAsk model.page) next )
