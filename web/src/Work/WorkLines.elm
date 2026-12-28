module Work.WorkLines exposing (Box, Extra, Place, Project, SessionNode, build, buildKeeping, followBoxes, keptIds, places, sessionOn)

{-| The Work section's tree: projects, then the sessions that run, have units
or have something to show, then those units.
-}

import Dict exposing (Dict)
import State.Changes.Refusals as Refusals
import State.Changes.RemovedSessions as RemovedSessions
import State.Changes.SessionMessages as SessionMessages
import State.Snapshot as Snapshot exposing (Status(..), lineId)


type alias Project =
    { name : String
    , sessions : List SessionNode
    }


type alias SessionNode =
    { id : String
    , label : String
    , waiting : Int
    , units : List Snapshot.Unit
    , status : String -- empty for none, and for a session that no longer runs
    , withoutDocket : Bool
    , inTerminal : Bool -- the session waits for the owner in its terminal
    , takesMessages : Bool -- its running line does, and no box of it is open
    , messages : List SessionMessages.SessionMessage
    , box : Maybe Box
    , idle : Maybe Snapshot.Session -- set when the session counts as idle
    , removal : Maybe RemovedSessions.RemovedSession -- a remove of it pressed on the Work section
    }


{-| What the page shows of sessions beside the snapshot.
-}
type alias Extra =
    { messages : List SessionMessages.SessionMessage
    , boxes : List Box
    , places : Dict String Place
    , removals : List RemovedSessions.RemovedSession
    }


{-| An open message box. Its key stays when its session goes on under a new id.
-}
type alias Box =
    { key : String
    , session : String
    , name : String
    , project : String
    , text : String
    }


{-| What the page last showed of a session.
-}
type alias Place =
    { name : String
    , projects : List String
    }


{-| A line for a session that neither runs nor has units.
-}
type alias KeptLine =
    { id : String
    , label : String
    , project : String
    }


{-| Group the snapshot's units and running sessions by project name, then by
session. A unit, message, box or removal under a running session's former id belongs to
that session. A running session with units has a line in each of their projects;
one with none is in its own project. A session that is idle, has a landing note,
can have its tab closed or has a message, a box or a removal pressed on the
Work section, and no such line, gets one with no
status, in the project of its box, else the first of its place, else its
message's, else that of its session's folder in the snapshot, else of its
removal's. A session with a remove docket has not refused takes no message. A
session's messages show on each of its lines, and its box on the line in the
box's project, or else on its first. Projects are ordered by name. A project's
sessions with units come first, by where their first unit stands in the
snapshot, then those with none by label and id, with the "no session" line last;
a session's units keep the snapshot's order.
-}
build : Extra -> Snapshot.Snapshot -> List Project
build =
    buildKeeping []


{-| build, where a session with a refused rename and no stack or line left keeps
a line too.
-}
buildKeeping : List Refusals.RefusedRename -> Extra -> Snapshot.Snapshot -> List Project
buildKeeping refused extra board =
    let
        kept : List KeptLine
        kept =
            List.map (keptLine refused extra board) (keptIds refused extra board)
    in
    (List.map .project board.units ++ List.map .project (withoutUnits board) ++ List.map .project kept)
        |> unique
        |> List.sort
        |> List.map (projectNode extra board kept)


{-| The sessions that neither run nor have units and get a line for being idle,
having a landing note or a closable tab, or having a message, a box or a removal
pressed on the Work section, and those of the refused renames that have no
stack.
-}
keptIds : List Refusals.RefusedRename -> Extra -> Snapshot.Snapshot -> List String
keptIds refused extra board =
    let
        stacked : String -> Bool
        stacked id =
            List.any (\s -> s.session == id && Snapshot.hasThreads s) board.sessions

        lined : List String
        lined =
            List.map .session board.running ++ List.map (.session >> lineId board.running) board.units
    in
    (List.map .session extra.boxes
        ++ List.map .session extra.messages
        ++ List.map .session (Snapshot.idleSessions board)
        ++ List.map .session (List.filter RemovedSessions.followsLanding board.sessions)
        ++ List.map .session (List.filter .onWork extra.removals)
        ++ List.filter (not << stacked) (List.map .session refused)
    )
        |> List.map (lineId board.running)
        |> unique
        |> List.filter (\id -> id /= "" && not (List.member id lined))


keptLine : List Refusals.RefusedRename -> Extra -> Snapshot.Snapshot -> String -> KeptLine
keptLine refused extra board id =
    let
        renaming : Maybe Refusals.RefusedRename
        renaming =
            List.head (List.filter (\r -> lineId board.running r.session == id) refused)

        box : Maybe Box
        box =
            List.head (List.filter (\b -> b.session == id) extra.boxes)

        place : Maybe Place
        place =
            Dict.get id extra.places

        message : Maybe SessionMessages.SessionMessage
        message =
            List.head (List.filter (\m -> m.session == id) extra.messages)

        session : Maybe Snapshot.Session
        session =
            List.head (List.filter (\s -> s.session == id) board.sessions)

        removal : Maybe RemovedSessions.RemovedSession
        removal =
            List.head (List.filter (\r -> r.session == id) extra.removals)
    in
    { id = id
    , label =
        firstFilled
            [ Maybe.map .name box
            , Maybe.map .name place
            , Maybe.map .name message
            , Maybe.andThen .name session
            , Maybe.map .name removal
            , Maybe.map .old renaming
            ]
            (String.left 8 id)
    , project =
        firstFilled
            [ Maybe.map .project box
            , Maybe.andThen (.projects >> List.head) place
            , Maybe.map .project message
            , Maybe.map (.project >> folderProject) session
            , Maybe.map (.project >> folderProject) removal
            , Maybe.map .project renaming
            ]
            ""
    }


{-| The first that is there and not empty, else the fallback.
-}
firstFilled : List (Maybe String) -> String -> String
firstFilled candidates fallback =
    candidates
        |> List.filterMap identity
        |> List.filter (\c -> c /= "")
        |> List.head
        |> Maybe.withDefault fallback


{-| The base name of the folder, or of the repository above .claude/worktrees/.
-}
folderProject : String -> String
folderProject folder =
    String.split "/.claude/worktrees/" folder
        |> List.head
        |> Maybe.withDefault folder
        |> String.split "/"
        |> List.reverse
        |> List.head
        |> Maybe.withDefault folder


{-| What was last shown of each session: those the snapshot gives a line, the
running ones under their former ids too, as this snapshot has them, and the
others as before. A session that does not run is in its units' projects, and
keeps the name kept before when its units have none.
-}
places : Snapshot.Snapshot -> Dict String Place -> Dict String Place
places board before =
    let
        unitsOf : String -> List Snapshot.Unit
        unitsOf id =
            List.filter (\u -> lineId board.running u.session == id) board.units

        unitProjects : List Snapshot.Unit -> List String
        unitProjects =
            List.map .project >> unique >> List.sort

        running : Snapshot.Running -> List ( String, Place )
        running session =
            let
                projects : List String
                projects =
                    unitProjects (unitsOf session.session)

                place : Place
                place =
                    { name = session.name
                    , projects =
                        if List.isEmpty projects then
                            [ session.project ]

                        else
                            projects
                    }
            in
            List.map (\id -> ( id, place )) (session.session :: session.formerly)

        stopped : String -> ( String, Place )
        stopped id =
            let
                units : List Snapshot.Unit
                units =
                    unitsOf id
            in
            ( id
            , { name =
                    firstFilled
                        (List.map (.sessionName >> Just) units ++ [ Maybe.map .name (Dict.get id before) ])
                        ""
              , projects = unitProjects units
              }
            )

        stoppedIds : List String
        stoppedIds =
            board.units
                |> List.map (.session >> lineId board.running)
                |> unique
                |> List.filter (\id -> id /= "" && not (List.any (\r -> r.session == id) board.running))
    in
    Dict.union (Dict.fromList (List.concatMap running board.running ++ List.map stopped stoppedIds)) before


{-| Moves each box of a running session's former id to the id it has now. Boxes
that then share a session become the first of them, with the texts on a line
each.
-}
followBoxes : List Snapshot.Running -> List Box -> List Box
followBoxes running boxes =
    let
        moved : List Box
        moved =
            List.map (\b -> { b | session = lineId running b.session }) boxes

        joined : String -> Maybe Box
        joined session =
            case List.filter (\b -> b.session == session) moved of
                first :: rest ->
                    Just { first | text = String.join "\n" (List.map .text (first :: rest)) }

                [] ->
                    Nothing
    in
    List.filterMap joined (unique (List.map .session moved))


{-| The running session named on a bead: that of the snapshot's first unit of
the bead's id in the project, under its current id and labelled as its line is.
None when there is no such unit or its session does not run.
-}
sessionOn : Snapshot.Snapshot -> String -> String -> Maybe { session : String, label : String }
sessionOn board project bead =
    board.units
        |> List.filter (\u -> u.project == project && u.unit == bead)
        |> List.head
        |> Maybe.andThen (\u -> runningAs board.running (lineId board.running u.session))
        |> Maybe.map (\r -> { session = r.session, label = label r.session (Just r) [] })


{-| The running sessions that no unit belongs to.
-}
withoutUnits : Snapshot.Snapshot -> List Snapshot.Running
withoutUnits board =
    let
        withUnits : List String
        withUnits =
            List.map (.session >> lineId board.running) board.units
    in
    List.filter (\r -> not (List.member r.session withUnits)) board.running


projectNode : Extra -> Snapshot.Snapshot -> List KeptLine -> String -> Project
projectNode extra board kept name =
    let
        units : List Snapshot.Unit
        units =
            List.filter (\u -> u.project == name) board.units

        ids : List String
        ids =
            unique (List.map (.session >> lineId board.running) units)

        node : String -> SessionNode
        node id =
            sessionNode board units id
                |> withMessages extra board
                |> withRemoval extra board
                |> withBox extra board (lineProjects board kept id) name

        withUnits : List SessionNode
        withUnits =
            ids
                |> List.filter (\id -> id /= "")
                |> List.map node

        keptNode : KeptLine -> SessionNode
        keptNode line =
            let
                bare : SessionNode
                bare =
                    node line.id
            in
            { bare | label = line.label }

        others : List SessionNode
        others =
            (withoutUnits board
                |> List.filter (\r -> r.project == name)
                |> List.map (.session >> node)
            )
                ++ (kept |> List.filter (\k -> k.project == name) |> List.map keptNode)
                |> List.sortBy (\n -> ( n.label, n.id ))

        noSession : List SessionNode
        noSession =
            ids
                |> List.filter (\id -> id == "")
                |> List.map node
    in
    { name = name
    , sessions = withUnits ++ others ++ noSession
    }


{-| The projects that hold a line of the session, ordered by name.
-}
lineProjects : Snapshot.Snapshot -> List KeptLine -> String -> List String
lineProjects board kept id =
    let
        unitProjects : List String
        unitProjects =
            board.units
                |> List.filter (\u -> lineId board.running u.session == id)
                |> List.map .project
    in
    (unitProjects
        ++ (withoutUnits board |> List.filter (\r -> r.session == id) |> List.map .project)
        ++ (kept |> List.filter (\k -> k.id == id) |> List.map .project)
    )
        |> unique
        |> List.sort


{-| The line with no message, box or removal.
-}
sessionNode : Snapshot.Snapshot -> List Snapshot.Unit -> String -> SessionNode
sessionNode board projectUnits id =
    let
        units : List Snapshot.Unit
        units =
            List.filter (\u -> lineId board.running u.session == id) projectUnits

        running : Maybe Snapshot.Running
        running =
            runningAs board.running id
    in
    { id = id
    , label = label id running units
    , waiting = waitingFor board (unique (id :: List.map .session units))
    , units = units
    , status = Maybe.withDefault "" (Maybe.map statusText running)
    , withoutDocket = Maybe.map .docket running == Just "off"
    , inTerminal = Maybe.withDefault False (Maybe.map Snapshot.waitsInTerminal running)
    , takesMessages = Maybe.withDefault False (Maybe.map .takesMessages running)
    , messages = []
    , box = Nothing
    , idle = List.head (List.filter (\s -> s.session == id) (Snapshot.idleSessions board))
    , removal = Nothing
    }


{-| The running session of this current id.
-}
runningAs : List Snapshot.Running -> String -> Maybe Snapshot.Running
runningAs running id =
    List.head (List.filter (\r -> r.session == id) running)


withMessages : Extra -> Snapshot.Snapshot -> SessionNode -> SessionNode
withMessages extra board node =
    { node | messages = List.filter (\m -> lineId board.running m.session == node.id) extra.messages }


{-| The line with the session's removal, if pressed on the Work section, and
taking no message while docket has not refused a remove of it.
-}
withRemoval : Extra -> Snapshot.Snapshot -> SessionNode -> SessionNode
withRemoval extra board node =
    let
        removals : List RemovedSessions.RemovedSession
        removals =
            RemovedSessions.removalsOf board.running extra.removals node.id
    in
    { node
        | takesMessages = node.takesMessages && List.all (\r -> r.refused /= Nothing) removals
        , removal = List.head (List.filter .onWork removals)
    }


{-| The line in this project with the session's box, if it shows here; an open
box takes the button off all the session's lines.
-}
withBox : Extra -> Snapshot.Snapshot -> List String -> String -> SessionNode -> SessionNode
withBox extra board projects project node =
    case List.head (List.filter (\b -> lineId board.running b.session == node.id) extra.boxes) of
        Just box ->
            let
                showsHere : Bool
                showsHere =
                    box.project == project || (not (List.member box.project projects) && List.head projects == Just project)
            in
            { node
                | takesMessages = False
                , box =
                    if showsHere then
                        Just box

                    else
                        Nothing
            }

        Nothing ->
            node


statusText : Snapshot.Running -> String
statusText running =
    if Snapshot.waitsInTerminal running && running.waitingFor /= "" then
        running.status ++ ": " ++ running.waitingFor

    else
        running.status


{-| A running session is named by its session file, any other by its units.
-}
label : String -> Maybe Snapshot.Running -> List Snapshot.Unit -> String
label id running units =
    let
        names : List String
        names =
            case running of
                Just r ->
                    [ r.name ]

                Nothing ->
                    List.map .sessionName units
    in
    case List.filter (\n -> n /= "") names of
        name :: _ ->
            name

        [] ->
            if id == "" then
                "no session"

            else
                String.left 8 id


{-| How many asks of these sessions wait on the owner; the empty id has none.
-}
waitingFor : Snapshot.Snapshot -> List String -> Int
waitingFor board ids =
    board.sessions
        |> List.filter (\s -> s.session /= "" && List.member s.session ids)
        |> List.concatMap .cards
        |> List.filter (\c -> c.status == Open || c.status == Later)
        |> List.length


unique : List String -> List String
unique =
    List.foldl
        (\x seen ->
            if List.member x seen then
                seen

            else
                seen ++ [ x ]
        )
        []
