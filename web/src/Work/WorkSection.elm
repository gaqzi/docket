module Work.WorkSection exposing
    ( Context
    , Msg(..)
    , State
    , ViewConfig
    , WorkSessionConfig
    , decoder
    , encode
    , flaggedWorkSession
    , followBoard
    , identifiedWorkSession
    , initial
    , messageBox
    , messageBoxOf
    , noAgents
    , renamableWorkSession
    , reportStep
    , sessionMessage
    , settleWork
    , unfold
    , unit
    , update
    , viewWork
    , work
    , workLabel
    , workProject
    , workSession
    , workSummary
    , workTree
    )

{-| The Work section: what is open and folded there, its message boxes and where
its lines were drawn, what its messages do to them, how they are saved and how
the section is drawn, its sessions' units included. What the section lists, and
in what order, is WorkLines.elm's. It sends nothing itself: what it asks to be
done is returned as effects.
-}

import Browser.Dom as Dom
import Connection.Connection as Connection
import Connection.Effect exposing (Effect(..))
import Dict exposing (Dict)
import Html exposing (Attribute, Html, button, div, h2, p, span, text, textarea)
import Html.Attributes exposing (attribute, class, id, style, type_, value)
import Html.Events exposing (onClick, onInput)
import Html.Keyed as Keyed
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Kit.Controls exposing (ShiftKey, boolText, ifElse, onPlainEnter, unsentLabel)
import Kit.ReportStep as ReportStep
import Kit.RichView as RichView exposing (Anchor, textLinks)
import Kit.SavedFields as SavedFields
import Kit.Seats as Seats exposing (inSeats, orEmptyNodes)
import Sessions.LastMessages as LastMessages
import Sessions.Removing as Removing
import Sessions.Rename as Rename exposing (Naming, nameParts, renameButton, unnamed)
import Set exposing (Set)
import State.Changes.Change as Change
import State.Changes.Refusals as Refusals
import State.Changes.RemovedSessions as RemovedSessions
import State.Changes.SessionMessages as SessionMessages
import State.Changes.ShownSnapshot exposing (workLineId)
import State.Changes.UnsentChanges as UnsentChanges
import State.Snapshot as Snapshot exposing (Session, Snapshot)
import Task
import Time
import Work.Progress as Progress
import Work.SchedulerRuns as SchedulerRuns
import Work.WorkLines as WorkLines


type alias State =
    { workSeats : List Seats.Seat -- the section's projects and lines, not saved
    , messageBoxes : List WorkLines.Box -- the open message boxes
    , places : Dict String WorkLines.Place -- what was last shown of each session
    , openUnits : Set ( String, String )
    , foldedProjects : Set String
    }


initial : State
initial =
    { workSeats = []
    , messageBoxes = []
    , places = Dict.empty
    , openUnits = Set.empty
    , foldedProjects = Set.empty
    }


type Msg
    = UnitToggled String String
    | ProjectToggled String
    | MessagePressed String String -- the session and the project of the line
    | MessageTyped String String -- the box's key and its text
    | MessageSubmitted String
    | MessageCancelled String
    | MessagesDismissed String -- the session
    | RefusedMessageDismissed String -- the change's id


{-| What the section reads and does not own. drawn is the snapshot as the page
draws it, and renaming the project of the open rename box, "" for one on a
stack.
-}
type alias Context =
    { board : Snapshot
    , drawn : Snapshot
    , sync : UnsentChanges.Queue
    , renaming : Maybe String
    }


update : Context -> Msg -> State -> ( State, List (Effect Msg) )
update context msg state =
    case msg of
        MessagePressed session project ->
            openMessageBox context session project state

        MessageTyped key typed ->
            ( { state
                | messageBoxes =
                    List.map
                        (\b ->
                            if b.key == key then
                                { b | text = typed }

                            else
                                b
                        )
                        state.messageBoxes
              }
            , []
            )

        MessageSubmitted key ->
            case sendableBox key state of
                Just box ->
                    ( closeMessageBox key state
                    , [ Made (Change.draft (Change.Message { session = box.session, name = box.name, project = box.project, text = box.text })) ]
                    )

                Nothing ->
                    ( state, [] )

        MessageCancelled key ->
            ( closeMessageBox key state, [] )

        MessagesDismissed session ->
            ( state, [ Made (Change.draft (Change.Dismiss { session = session })) ] )

        RefusedMessageDismissed change ->
            ( state, [ DropRefusedMessage change ] )

        ProjectToggled project ->
            if Set.member project state.foldedProjects then
                ( unfold project state, [] )

            else
                ( { state | foldedProjects = Set.insert project state.foldedProjects }, [] )

        UnitToggled project unitId ->
            if Set.member ( project, unitId ) state.openUnits then
                ( { state | openUnits = Set.remove ( project, unitId ) state.openUnits }, [] )

            else
                ( { state | openUnits = Set.insert ( project, unitId ) state.openUnits }, [] )


reportStep : Msg -> ReportStep.Step
reportStep msg =
    case msg of
        UnitToggled _ _ ->
            ReportStep.Listed "UnitToggled"

        ProjectToggled _ ->
            ReportStep.Listed "ProjectToggled"

        MessagePressed _ _ ->
            ReportStep.Listed "MessagePressed"

        MessageTyped _ _ ->
            ReportStep.Typing "MessageTyped"

        MessageSubmitted _ ->
            ReportStep.Listed "MessageSubmitted"

        MessageCancelled _ ->
            ReportStep.Listed "MessageCancelled"

        MessagesDismissed _ ->
            ReportStep.Listed "MessagesDismissed"

        RefusedMessageDismissed _ ->
            ReportStep.Listed "RefusedMessageDismissed"


unfold : String -> State -> State
unfold project state =
    { state | foldedProjects = Set.remove project state.foldedProjects }


{-| Brings the boxes and the places up to a new snapshot.
-}
followBoard : Snapshot -> State -> State
followBoard board state =
    { state
        | messageBoxes = WorkLines.followBoxes board.running state.messageBoxes
        , places = WorkLines.places board state.places
    }


{-| The saved units, folded projects, boxes and places; a page saved without one
has none of it.
-}
decoder : Decoder State
decoder =
    Decode.map4
        (\openUnits foldedProjects messageBoxes places ->
            { initial | openUnits = openUnits, foldedProjects = foldedProjects, messageBoxes = messageBoxes, places = places }
        )
        (Decode.oneOf
            [ Decode.field "openUnits"
                (Decode.map Set.fromList
                    (Decode.list (Decode.map2 Tuple.pair (Decode.field "project" Decode.string) (Decode.field "unit" Decode.string)))
                )
            , Decode.succeed Set.empty
            ]
        )
        (SavedFields.foldedProjectsDecoder "foldedProjects")
        (Decode.oneOf [ Decode.field "messageBoxes" (Decode.list messageBoxDecoder), Decode.succeed [] ])
        (Decode.oneOf [ Decode.field "places" (Decode.dict placeDecoder), Decode.succeed Dict.empty ])


encode : Context -> State -> List ( String, Encode.Value )
encode context state =
    encodeOpenUnits state.openUnits
        ++ SavedFields.encodeFoldedProjects "foldedProjects" state.foldedProjects
        ++ encodeMessageBoxes state.messageBoxes
        ++ encodeKeptPlaces context state


{-| The Work section's tree: the snapshot's units and running sessions, with the
messages not picked up and the open boxes.
-}
workTree : Context -> State -> List WorkLines.Project
workTree context state =
    WorkLines.buildKeeping (Refusals.refusedRenames (UnsentChanges.refusals context.sync)) (workExtra context state) context.drawn


workExtra : Context -> State -> WorkLines.Extra
workExtra context state =
    { messages = SessionMessages.messages context.board (UnsentChanges.contents context.sync), boxes = state.messageBoxes, places = state.places, removals = RemovedSessions.removals context.board (UnsentChanges.contents context.sync) }


{-| Brings the open boxes' names and projects and the Work section's seats up to
the tree the page now shows. With no box open on the section the seats are made
anew, so that the page holds the lines in the order shown; with one, a line
stays where it was drawn, as moving it would take the cursor from its box.
-}
settleWork : Context -> State -> State
settleWork context state =
    let
        tree : List WorkLines.Project
        tree =
            workTree context state

        boxes : List WorkLines.Box
        boxes =
            List.map (boxAsShown tree) state.messageBoxes

        seen : List Seats.Seen
        seen =
            List.map (\p -> Seats.Seen p.name (List.map (\n -> Seats.Seen (lineName boxes n) []) p.sessions)) tree

        kept : List Seats.Seat
        kept =
            if List.isEmpty boxes && Maybe.withDefault "" context.renaming == "" then
                []

            else
                state.workSeats
    in
    { state | messageBoxes = boxes, workSeats = Seats.update seen kept }


{-| The box with the name and project of the line it shows on.
-}
boxAsShown : List WorkLines.Project -> WorkLines.Box -> WorkLines.Box
boxAsShown tree box =
    tree
        |> List.concatMap (\p -> List.map (Tuple.pair p.name) p.sessions)
        |> List.filter (\( _, node ) -> Maybe.map .key node.box == Just box.key)
        |> List.head
        |> Maybe.map (\( project, node ) -> { box | project = project, name = node.label })
        |> Maybe.withDefault box


{-| What a line's seat goes by: its session's box key while a box is open for it,
so that the line stays put when the session gets a new id; else its session's
id, marked when another session's box has that key.
-}
lineName : List WorkLines.Box -> WorkLines.SessionNode -> String
lineName boxes node =
    case List.head (List.filter (\b -> b.session == node.id) boxes) of
        Just box ->
            box.key

        Nothing ->
            if List.any (\b -> b.key == node.id) boxes then
                node.id ++ " "

            else
                node.id


{-| Opens an empty box on the session's line in this project and puts the cursor
in it; nothing for a session that has one.
-}
openMessageBox : Context -> String -> String -> State -> ( State, List (Effect Msg) )
openMessageBox context session project state =
    if List.any (\b -> b.session == session) state.messageBoxes then
        ( state, [] )

    else
        let
            name : String
            name =
                workTree context state
                    |> List.concatMap .sessions
                    |> List.filter (\n -> n.id == session)
                    |> List.head
                    |> Maybe.map .label
                    |> Maybe.withDefault ""

            box : WorkLines.Box
            box =
                { key = unusedBoxKey state.messageBoxes session, session = session, name = name, project = project, text = "" }
        in
        ( { state | messageBoxes = state.messageBoxes ++ [ box ] }
        , [ Do (Task.attempt (\_ -> ()) (Dom.focus ("message-box-" ++ box.key))) ]
        )


unusedBoxKey : List WorkLines.Box -> String -> String
unusedBoxKey boxes key =
    if List.any (\b -> b.key == key) boxes then
        unusedBoxKey boxes (key ++ "'")

    else
        key


messageBoxOf : String -> State -> Maybe WorkLines.Box
messageBoxOf key state =
    List.head (List.filter (\b -> b.key == key) state.messageBoxes)


closeMessageBox : String -> State -> State
closeMessageBox key state =
    { state | messageBoxes = List.filter (\b -> b.key /= key) state.messageBoxes }


{-| The box of this key while it holds a message to send; blank text is none.
-}
sendableBox : String -> State -> Maybe WorkLines.Box
sendableBox key state =
    messageBoxOf key state
        |> Maybe.andThen
            (\box ->
                if String.trim box.text == "" then
                    Nothing

                else
                    Just box
            )


{-| What the session's Work line calls it; Nothing when it has no line.
-}
workLabel : Context -> State -> String -> Maybe String
workLabel context state session =
    workTree context state
        |> List.concatMap .sessions
        |> List.filter (\node -> node.id == session)
        |> List.head
        |> Maybe.map .label


{-| Nothing is written when no box is open.
-}
encodeMessageBoxes : List WorkLines.Box -> List ( String, Encode.Value )
encodeMessageBoxes boxes =
    if List.isEmpty boxes then
        []

    else
        [ ( "messageBoxes", Encode.list encodeMessageBox boxes ) ]


encodeMessageBox : WorkLines.Box -> Encode.Value
encodeMessageBox box =
    Encode.object
        [ ( "key", Encode.string box.key )
        , ( "session", Encode.string box.session )
        , ( "name", Encode.string box.name )
        , ( "project", Encode.string box.project )
        , ( "text", Encode.string box.text )
        ]


messageBoxDecoder : Decoder WorkLines.Box
messageBoxDecoder =
    Decode.map5 WorkLines.Box
        (Decode.field "key" Decode.string)
        (Decode.field "session" Decode.string)
        (Decode.field "name" Decode.string)
        (Decode.field "project" Decode.string)
        (Decode.field "text" Decode.string)


{-| The places of the sessions with a message, a box or a kept line, which may
need a line of their own; nothing is written when there are none.
-}
encodeKeptPlaces : Context -> State -> List ( String, Encode.Value )
encodeKeptPlaces context state =
    let
        extra : WorkLines.Extra
        extra =
            workExtra context state

        shown : List String
        shown =
            List.map .session extra.boxes
                ++ List.map .session extra.messages
                ++ WorkLines.keptIds (Refusals.refusedRenames (UnsentChanges.refusals context.sync)) extra context.drawn

        lines : List String
        lines =
            context.board.running
                |> List.filter (\r -> List.any (\id -> id == r.session || List.member id r.formerly) shown)
                |> List.map .session

        kept : Dict String WorkLines.Place
        kept =
            Dict.filter (\id _ -> List.member id shown || List.member id lines) state.places
    in
    if Dict.isEmpty kept then
        []

    else
        [ ( "places", Encode.dict identity encodePlace kept ) ]


encodePlace : WorkLines.Place -> Encode.Value
encodePlace place =
    Encode.object [ ( "name", Encode.string place.name ), ( "projects", Encode.list Encode.string place.projects ) ]


placeDecoder : Decoder WorkLines.Place
placeDecoder =
    Decode.map2 WorkLines.Place
        (Decode.field "name" Decode.string)
        (Decode.field "projects" (Decode.list Decode.string))


{-| The units opened in the work tree; nothing when none is, as a page saved before them.
-}
encodeOpenUnits : Set ( String, String ) -> List ( String, Encode.Value )
encodeOpenUnits openUnits =
    if Set.isEmpty openUnits then
        []

    else
        [ ( "openUnits"
          , Encode.set
                (\( project, unit_ ) -> Encode.object [ ( "project", Encode.string project ), ( "unit", Encode.string unit_ ) ])
                openUnits
          )
        ]


{-| What the section is drawn from beside its state. shift is what a box is told
of Shift, links where a press in a session's text goes, and onBead with its two
neighbours the presses on a unit's bead, given the bead and the project. Rename,
Removing and LastMessages draw their parts of a line from their states and
contexts.
-}
type alias ViewConfig msg =
    { toMsg : Msg -> msg
    , context : Context
    , connection : Connection.State
    , boardArrived : Bool
    , shift : String -> Maybe (ShiftKey msg)
    , links : Session -> RichView.Links msg
    , onBead : String -> String -> msg
    , onBeadHover : String -> String -> Anchor -> msg
    , onBeadLeave : msg
    , rename : Rename.State
    , renameContext : Rename.Context
    , onRename : Rename.Msg -> msg
    , removing : Removing.State
    , removingContext : Removing.Context
    , onRemoving : Removing.Msg -> msg
    , lastMessages : LastMessages.State
    , onLastMessages : LastMessages.Msg -> msg
    }


viewWork : ViewConfig msg -> State -> Html msg
viewWork config state =
    let
        tree : List WorkLines.Project
        tree =
            workTree config.context state

        runs : List Snapshot.Run
        runs =
            SchedulerRuns.listed config.connection config.context.drawn.schedulerRuns

        viewedRuns : Html msg
        viewedRuns =
            SchedulerRuns.view config.connection runs
    in
    if not (List.isEmpty tree) then
        work
            { runs = viewedRuns
            , projects =
                orEmptyNodes
                    (inSeats state.workSeats
                        (List.indexedMap (\order project -> ( project.name, viewWorkProject config state order project )) tree)
                    )
            }

    else
        let
            idle : Html msg
            idle =
                if config.boardArrived && not (SchedulerRuns.anyUnderWay runs) then
                    noAgents

                else
                    text ""
        in
        if List.isEmpty runs then
            idle

        else
            work { runs = viewedRuns, projects = [ ( "/no-agents", idle ) ] }


{-| The project's element, placed `order`th by CSS, with its lines in their
seats.
-}
viewWorkProject : ViewConfig msg -> State -> Int -> WorkLines.Project -> List Seats.Seat -> Html msg
viewWorkProject config state order project seats =
    placed order
        (workProject
            { name = project.name
            , units = List.concatMap .units project.sessions
            , folded = Set.member project.name state.foldedProjects
            , waiting = List.sum (List.map .waiting project.sessions)
            , inTerminal = List.any .inTerminal project.sessions
            , idle = List.any (\node -> node.idle /= Nothing) project.sessions
            , onToggle = config.toMsg (ProjectToggled project.name)
            , sessions =
                orEmptyNodes
                    (inSeats seats
                        (List.indexedMap
                            (\index node ->
                                ( lineName state.messageBoxes node
                                , \_ -> placed index (viewWorkSession config state project.name node)
                                )
                            )
                            project.sessions
                        )
                    )
            }
        )


{-| The element at this place among its siblings, wherever the page holds it.
-}
placed : Int -> Html msg -> Html msg
placed order piece =
    div [ style "order" (String.fromInt order) ] [ piece ]


{-| What stands under a session's Work line: that it was removed there, then what
`held`, the snapshot's session the line shows, has: its messages when it is
idle, what closing its tab shows, and Remove when the line offers it.
-}
viewAbout : ViewConfig msg -> WorkLines.SessionNode -> Maybe Session -> List ( String, Html msg )
viewAbout config node held =
    let
        removed : Html msg
        removed =
            case node.removal of
                Just removal ->
                    Removing.removedLine { name = removal.name, unsent = removal.unsent, refused = removal.refused }

                Nothing ->
                    text ""

        idleMessages : Html msg
        idleMessages =
            Maybe.map2 (\session idle -> LastMessages.workIdle (config.links session) (LastMessages.lastMessagesOf config.onLastMessages config.lastMessages idle)) held node.idle
                |> Maybe.withDefault (text "")

        close : List ( String, Html msg )
        close =
            held
                |> Maybe.map (Removing.closeOf config.onRemoving config.removingContext)
                |> Maybe.withDefault { onClose = Nothing, unsent = False, refused = Nothing }
                |> Removing.viewClose

        remove : Html msg
        remove =
            case held of
                Just session ->
                    if RemovedSessions.offersRemove config.context.drawn node.id then
                        Removing.viewRemove node.label (Removing.removeOf config.onRemoving config.removing session)

                    else
                        text ""

                Nothing ->
                    text ""
    in
    -- Keyed, with a seat for every element and an empty node for one not shown,
    -- so that a focused or pressed Remove never turns into Close tab.
    ( "removed", removed ) :: ( "messages", idleMessages ) :: close ++ [ ( "remove", remove ) ]


{-| Since when the session's run has been flagged idle after its nudge; Nothing
for a session that is not idle or has no such run.
-}
stalledSince : List Snapshot.Run -> Session -> Maybe Time.Posix
stalledSince runs session =
    if session.idleSince == Nothing then
        Nothing

    else
        runs
            |> List.filter (\run -> Just run.epic == session.scheduledFor)
            |> List.filterMap idleAfterNudge
            |> List.head


idleAfterNudge : Snapshot.Run -> Maybe Time.Posix
idleAfterNudge run =
    case run.flag of
        Just (Snapshot.IdleAfterNudge at) ->
            Just at

        _ ->
            Nothing


viewWorkSession : ViewConfig msg -> State -> String -> WorkLines.SessionNode -> Html msg
viewWorkSession config state projectName node =
    let
        -- Nothing while the line's removal is pending or taken, so that only
        -- the Removed line stands under it.
        held : Maybe Session
        held =
            if Maybe.map .refused node.removal == Just Nothing then
                Nothing

            else
                List.head (List.filter (\s -> s.session == node.id) config.context.drawn.sessions)

        idleStatus : Maybe String
        idleStatus =
            node.idle
                |> Maybe.andThen .idleSince
                |> Maybe.map (\since -> "idle since " ++ Connection.timeSince config.connection since)

        stalledStatus : Maybe String
        stalledStatus =
            held
                |> Maybe.andThen (stalledSince config.context.drawn.schedulerRuns)
                |> Maybe.map (SchedulerRuns.stalledWords config.connection)

        -- The flag stands in the place of "idle since", or after the status of
        -- a line that does not say it.
        ( status, draw ) =
            case ( idleStatus, stalledStatus ) of
                ( Just _, Just stalled ) ->
                    ( stalled, renamableWorkSession )

                ( Nothing, Just stalled ) ->
                    ( node.status, \attributes -> flaggedWorkSession attributes stalled )

                _ ->
                    ( Maybe.withDefault node.status idleStatus, renamableWorkSession )
    in
    draw [ id (workLineId projectName node.id) ]
        (Rename.namingOf config.onRename config.renameContext (config.shift Rename.renameBoxKey) config.rename { session = node.id, project = projectName } node.label)
        { label = node.label
        , status = status
        , marked = node.idle /= Nothing || node.inTerminal
        , about = viewAbout config node held
        , note = Maybe.andThen Snapshot.landingNote held
        , withoutDocket = node.withoutDocket
        , waiting = node.waiting
        , onMessage =
            if node.takesMessages then
                Just (config.toMsg (MessagePressed node.id projectName))

            else
                Nothing
        , messages = List.map (viewSessionMessage config.toMsg) node.messages
        , box = Maybe.map (viewMessageBox config node.label) node.box
        , units =
            List.map
                (\u ->
                    unit
                        { open = Set.member ( projectName, u.unit ) state.openUnits
                        , onToggle = config.toMsg (UnitToggled projectName u.unit)
                        , prefixes = config.context.board.prefixes
                        , onBead = \beadId -> config.onBead beadId projectName
                        , onBeadHover = \beadId anchor -> config.onBeadHover beadId projectName anchor
                        , onBeadLeave = config.onBeadLeave
                        , connection = config.connection
                        }
                        u
                )
                node.units
        }


viewMessageBox : ViewConfig msg -> String -> WorkLines.Box -> Html msg
viewMessageBox config label box =
    messageBox
        { key = box.key
        , label = label
        , text = box.text
        , onType = MessageTyped box.key >> config.toMsg
        , onSend = config.toMsg (MessageSubmitted box.key)
        , onCancel = config.toMsg (MessageCancelled box.key)
        , shift = config.shift box.key
        }


viewSessionMessage : (Msg -> msg) -> SessionMessages.SessionMessage -> Html msg
viewSessionMessage toMsg message =
    let
        bare : { text : String, state : Maybe String, unsent : Bool, refused : Maybe String, onDismiss : Maybe msg }
        bare =
            { text = message.text, state = Nothing, unsent = False, refused = Nothing, onDismiss = Nothing }

        gone : String -> Maybe String -> Html msg
        gone state why =
            sessionMessage { bare | state = Just state, refused = why, onDismiss = Just (toMsg (MessagesDismissed message.session)) }
    in
    case message.state of
        SessionMessages.NotPickedUp ->
            sessionMessage { bare | state = Just "not picked up yet" }

        SessionMessages.EndedBefore why ->
            gone "not picked up, the session has ended" why

        SessionMessages.ReplacedBefore why ->
            gone "not picked up, the session was replaced" why

        SessionMessages.MessageUnsent ->
            sessionMessage { bare | unsent = True }

        SessionMessages.MessageRefused change why ->
            sessionMessage { bare | refused = Just why, onDismiss = Just (toMsg (RefusedMessageDismissed change)) }


{-| What Work reads when the snapshot has no units and no running sessions.
-}
noAgents : Html msg
noAgents =
    p [ attribute "data-piece" "no-agents", attribute "data-state" "default" ] [ text "No agents at work" ]


{-| The work section: a heading, then the scheduler's runs and the given
projects. A project's name has no "/", so no key of the section's own is one.
-}
work : { runs : Html msg, projects : List ( String, Html msg ) } -> Html msg
work config =
    Keyed.node "section"
        [ id "work", attribute "data-piece" "work", attribute "data-state" "default" ]
        (( "heading", h2 [] [ text "Work" ] ) :: ( "/runs", config.runs ) :: config.projects)


{-| One project in the work section: a header button holding a chevron, the
name, a summary of its units' states and, when folded, how many asks wait;
then, unless folded, the given sessions. The header says whether a unit
is blocked on the owner, a session waits in its terminal (`inTerminal`) or a
session is idle (`idle`).
-}
workProject :
    { name : String
    , units : List Snapshot.Unit
    , folded : Bool
    , waiting : Int
    , inTerminal : Bool
    , idle : Bool
    , onToggle : msg
    , sessions : List ( String, Html msg )
    }
    -> Html msg
workProject config =
    let
        blockedOnOwner : Bool
        blockedOnOwner =
            List.any (\u -> Tuple.first (unitStanding u) == "blocked on you") config.units
    in
    Keyed.node "div"
        [ class "work-project"
        , attribute "data-piece" "work-project"
        , attribute "data-state" (ifElse config.folded "folded" "unfolded")
        ]
        (( "header", projectHeader config (blockedOnOwner || config.inTerminal || config.idle) )
            :: (if config.folded then
                    []

                else
                    config.sessions
               )
        )


projectHeader : { a | name : String, units : List Snapshot.Unit, folded : Bool, waiting : Int, onToggle : msg } -> Bool -> Html msg
projectHeader config blocked =
    button
        [ class "project-header"
        , attribute "data-part" "header"
        , type_ "button"
        , attribute "aria-expanded" (boolText (not config.folded))
        , attribute "data-blocked" (boolText blocked)
        , onClick config.onToggle
        ]
        ([ span [] [ text (ifElse config.folded "▸" "▾") ]
         , span [ attribute "data-part" "name" ] [ text config.name ]
         ]
            ++ projectSummary config.units
            ++ (if config.folded && config.waiting > 0 then
                    [ span [ attribute "data-part" "waiting" ] [ text (waitingText config.waiting) ] ]

                else
                    []
               )
        )


{-| The project header's count of units by state, or nothing when there are
no units to count.
-}
projectSummary : List Snapshot.Unit -> List (Html msg)
projectSummary units =
    let
        states : List ( String, Int )
        states =
            workSummary units
    in
    if List.isEmpty states then
        []

    else
        let
            label : String
            label =
                String.join ", " (List.map (\( state, count ) -> String.fromInt count ++ " " ++ state) states)
        in
        [ span
            [ attribute "data-part" "summary"
            , attribute "role" "img"
            , attribute "aria-label" label
            , Html.Attributes.title label
            ]
            [ text (String.join " " (List.map (\( state, count ) -> unitIcon state ++ String.fromInt count) states)) ]
        ]


{-| How many units are in each state, as the state's name and count, only the
states present, in a fixed order whatever the units' order.
-}
workSummary : List Snapshot.Unit -> List ( String, Int )
workSummary units =
    let
        states : List String
        states =
            List.map (unitStanding >> Tuple.first) units
    in
    [ "ready to land", "blocked on you", "blocked until", "blocked", "working", "stopped", "landed", "other" ]
        |> List.map (\state -> ( state, List.length (List.filter ((==) state) states) ))
        |> List.filter (\( _, count ) -> count > 0)


{-| One session under a project: a line with its label, its status (shown
unless empty, and with `data-marked` when `marked`), whether it runs without
docket, its landing note (with `note`), how many asks wait on the owner (shown
only above zero) and, with
`onMessage`, the Message button; then the given `about` elements, messages,
message box and units. `about`, the messages and the box keep their places
whatever comes and goes, so that the box keeps the cursor.
-}
workSession : WorkSessionConfig msg -> Html msg
workSession config =
    workSessionWith [] Nothing (unnamed config.label) config


{-| workSession whose label can be renamed as `naming` says.
-}
renamableWorkSession : List (Attribute msg) -> Naming msg -> WorkSessionConfig msg -> Html msg
renamableWorkSession attributes =
    workSessionWith attributes Nothing


type alias WorkSessionConfig msg =
    { label : String
    , status : String
    , marked : Bool
    , about : List ( String, Html msg ) -- each element under a key of its own
    , withoutDocket : Bool
    , waiting : Int
    , units : List (Html msg)
    , onMessage : Maybe msg
    , messages : List (Html msg)
    , box : Maybe (Html msg)
    , note : Maybe String
    }


{-| workSession with an element id, for the page to scroll to.
-}
identifiedWorkSession : String -> WorkSessionConfig msg -> Html msg
identifiedWorkSession elementId config =
    workSessionWith [ id elementId ] Nothing (unnamed config.label) config


{-| renamableWorkSession with a flag, marked as a status, right after the
status.
-}
flaggedWorkSession : List (Attribute msg) -> String -> Naming msg -> WorkSessionConfig msg -> Html msg
flaggedWorkSession attributes flag =
    workSessionWith attributes (Just flag)


workSessionWith : List (Attribute msg) -> Maybe String -> Naming msg -> WorkSessionConfig msg -> Html msg
workSessionWith attributes flag naming config =
    div (class "work-session" :: attribute "data-piece" "work-session" :: attributes)
        (div [ class "session-line" ]
            (nameParts (unitPart "label" naming.name) naming
                ++ (if config.status == "" then
                        []

                    else
                        [ sessionStatus config.marked config.status ]
                   )
                ++ (case flag of
                        Just words ->
                            [ sessionStatus True words ]

                        Nothing ->
                            []
                   )
                ++ (if config.withoutDocket then
                        [ unitPart "no-docket" "without docket" ]

                    else
                        []
                   )
                ++ (case config.note of
                        Just note ->
                            [ unitPart "landing" note ]

                        Nothing ->
                            []
                   )
                ++ (if config.waiting == 0 then
                        []

                    else
                        [ unitPart "waiting" (waitingText config.waiting) ]
                   )
                ++ renameButton naming
                ++ (case config.onMessage of
                        Just onMessage ->
                            [ messageButton config.label onMessage ]

                        Nothing ->
                            []
                   )
            )
            :: Keyed.node "div" [ attribute "data-part" "about" ] config.about
            :: div [ attribute "data-part" "messages" ] config.messages
            :: Maybe.withDefault (text "") config.box
            :: config.units
        )


sessionStatus : Bool -> String -> Html msg
sessionStatus marked status =
    div
        (attribute "data-part" "status"
            :: (if marked then
                    [ attribute "data-marked" "true" ]

                else
                    []
               )
        )
        [ text status ]


messageButton : String -> msg -> Html msg
messageButton label onPress =
    button
        [ attribute "data-part" "message-button"
        , type_ "button"
        , attribute "aria-label" ("Message " ++ label)
        , onClick onPress
        ]
        [ text "Message" ]


{-| A message not picked up, under its session's line: its text, where it is
(`state`, shown when given), that the page has yet to send it, why docket
refused it or its Dismiss, and, with `onDismiss`, a Dismiss button.
-}
sessionMessage :
    { text : String
    , state : Maybe String
    , unsent : Bool
    , refused : Maybe String
    , onDismiss : Maybe msg
    }
    -> Html msg
sessionMessage config =
    div [ attribute "data-part" "message" ]
        (div [ attribute "data-part" "message-text" ] [ text ("Message: " ++ config.text) ]
            :: List.filterMap identity
                [ Maybe.map (unitPart "message-state") config.state
                , if config.unsent then
                    Just (unitPart "unsent" (unsentLabel False))

                  else
                    Nothing
                , Maybe.map (\why -> unitPart "refused" ("Not sent: " ++ why)) config.refused
                , Maybe.map
                    (\onDismiss -> button [ attribute "data-part" "dismiss", type_ "button", onClick onDismiss ] [ text "Dismiss" ])
                    config.onDismiss
                ]
        )


{-| The box a message to the session called `label` is written in, with Send and
Cancel. Enter sends, as onPlainEnter has it.
-}
messageBox :
    { key : String
    , label : String
    , text : String
    , onType : String -> msg
    , onSend : msg
    , onCancel : msg
    , shift : Maybe (ShiftKey msg)
    }
    -> Html msg
messageBox config =
    div [ attribute "data-part" "message-box" ]
        [ textarea
            ([ id ("message-box-" ++ config.key)
             , attribute "aria-label" ("Message to " ++ config.label)
             , value config.text
             , onInput config.onType
             ]
                ++ onPlainEnter config.shift config.onSend
            )
            []
        , button [ attribute "data-part" "send", type_ "button", onClick config.onSend ] [ text "Send" ]
        , button [ attribute "data-part" "cancel", type_ "button", onClick config.onCancel ] [ text "Cancel" ]
        ]


waitingText : Int -> String
waitingText count =
    if count == 1 then
        "1 thread waiting"

    else
        String.fromInt count ++ " threads waiting"


{-| One unit of work, drawn from its record in the snapshot: a row holding its
icon, its id (a bead link when the id has a known prefix) and a button with its
title, then its progress when it has one, and, when open, its details. A click
on the row toggles the details; the bead link does not. The state and the icon's
accessible name say how the owner should read it.
-}
unit :
    { open : Bool
    , onToggle : msg
    , prefixes : List String
    , onBead : String -> msg
    , onBeadHover : String -> Anchor -> msg
    , onBeadLeave : msg
    , connection : Connection.State
    }
    -> Snapshot.Unit
    -> Html msg
unit config u =
    let
        ( state, label ) =
            unitStanding u
    in
    div
        [ class "unit", attribute "data-piece" "unit", attribute "data-state" state ]
        (div
            [ class "unit-line", onClick config.onToggle ]
            [ span
                [ attribute "data-part" "icon"
                , attribute "role" "img"
                , attribute "aria-label" label
                , Html.Attributes.title label
                ]
                [ text (unitIcon state) ]
            , span [ attribute "data-part" "id" ]
                (textLinks { prefixes = config.prefixes, onBead = config.onBead, onBeadHover = config.onBeadHover, onBeadLeave = config.onBeadLeave, project = "", onFile = \path _ -> config.onBead path } u.unit)
            , button
                [ attribute "data-part" "line"
                , type_ "button"
                , attribute "aria-expanded"
                    (if config.open then
                        "true"

                     else
                        "false"
                    )
                ]
                [ span [ attribute "data-part" "title" ] [ text u.title ] ]
            ]
            :: List.filterMap identity
                [ Progress.shown u |> Maybe.map (Progress.line config.connection u >> unitPart "progress") ]
            ++ (if config.open then
                    [ unitDetails config.connection u label ]

                else
                    []
               )
        )


unitDetails : Connection.State -> Snapshot.Unit -> String -> Html msg
unitDetails connection u label =
    div [ attribute "data-part" "details" ]
        (unitPart "standing" label
            :: (if u.stopped then
                    [ unitPart "was" (Tuple.second (unitStanding { u | stopped = False })) ]

                else
                    []
               )
            ++ [ unitPart "step" u.step
               , unitPart "why" u.why
               ]
            ++ List.filterMap identity
                [ unitPartIfPresent "branch" u.branch
                , unitPartIfPresent "land" u.land
                , Progress.shown u |> Maybe.map (\progress -> unitPart "started" ("started " ++ Connection.timeSince connection progress.started))
                ]
            ++ List.map (unitPart "leftover") u.leftovers
        )


unitIcon : String -> String
unitIcon state =
    case state of
        "working" ->
            "▶"

        "blocked on you" ->
            "!"

        "blocked until" ->
            "◷"

        "blocked" ->
            "‖"

        "ready to land" ->
            "✓"

        "landed" ->
            "○"

        "stopped" ->
            "■"

        _ ->
            "?"


unitStanding : Snapshot.Unit -> ( String, String )
unitStanding u =
    if u.stopped then
        ( "stopped", "stopped" )

    else if u.standing == "done" then
        ( "ready to land", "ready to land" )

    else if Snapshot.blockedOnOwner u then
        ( "blocked on you", "blocked on you" )

    else if u.standing == "blocked" && u.until /= "" then
        ( "blocked until", "blocked until " ++ u.until )

    else if u.standing == "blocked" || u.standing == "working" || u.standing == "landed" then
        ( u.standing, u.standing )

    else if u.standing == "" then
        ( "other", "unknown" )

    else
        ( "other", u.standing )


unitPart : String -> String -> Html msg
unitPart name value =
    div [ attribute "data-part" name ] [ text value ]


unitPartIfPresent : String -> String -> Maybe (Html msg)
unitPartIfPresent name value =
    if value == "" then
        Nothing

    else
        Just (unitPart name value)
