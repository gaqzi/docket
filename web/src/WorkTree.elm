module WorkTree exposing (Project, SessionNode, build, sessionOn)

{-| The Work section's tree: projects, then the sessions that run or have units
in them, then those units.
-}

import Board exposing (Status(..))


type alias Project =
    { name : String
    , sessions : List SessionNode
    }


type alias SessionNode =
    { id : String
    , label : String
    , waiting : Int
    , units : List Board.Unit
    , status : String -- empty for none, and for a session that no longer runs
    , withoutDocket : Bool
    , inTerminal : Bool -- the session waits for the owner in its terminal
    }


{-| Group the board's units and running sessions by project name, then by
session. A unit under a running session's former id belongs to that session. A
running session with units has a line in each of their projects; one with none
is in its own project. Projects are ordered by name. A project's sessions with
units come first, by where their first unit stands in the board, then those
with none by label and id, with the "no session" line last; a session's units
keep the board's order.
-}
build : Board.Board -> List Project
build board =
    (List.map .project board.units ++ List.map .project (withoutUnits board))
        |> unique
        |> List.sort
        |> List.map (projectNode board)


{-| The running session named on a bead: that of the board's first unit of the
bead's id in the project, under its current id and labelled as its line is.
None when there is no such unit or its session does not run.
-}
sessionOn : Board.Board -> String -> String -> Maybe { session : String, label : String }
sessionOn board project bead =
    board.units
        |> List.filter (\u -> u.project == project && u.unit == bead)
        |> List.head
        |> Maybe.andThen (\u -> runningAs board.running (lineId board.running u.session))
        |> Maybe.map (\r -> { session = r.session, label = label r.session (Just r) [] })


{-| The running sessions that no unit belongs to.
-}
withoutUnits : Board.Board -> List Board.Running
withoutUnits board =
    let
        withUnits : List String
        withUnits =
            List.map (.session >> lineId board.running) board.units
    in
    List.filter (\r -> not (List.member r.session withUnits)) board.running


{-| The id of the line a session id shows on: the running session that has or
had the id, else the id itself.
-}
lineId : List Board.Running -> String -> String
lineId running id =
    running
        |> List.filter (\r -> r.session == id || List.member id r.formerly)
        |> List.head
        |> Maybe.map .session
        |> Maybe.withDefault id


projectNode : Board.Board -> String -> Project
projectNode board name =
    let
        units : List Board.Unit
        units =
            List.filter (\u -> u.project == name) board.units

        ids : List String
        ids =
            unique (List.map (.session >> lineId board.running) units)

        withUnits : List SessionNode
        withUnits =
            ids
                |> List.filter (\id -> id /= "")
                |> List.map (sessionNode board units)

        others : List SessionNode
        others =
            withoutUnits board
                |> List.filter (\r -> r.project == name)
                |> List.map (.session >> sessionNode board units)
                |> List.sortBy (\node -> ( node.label, node.id ))

        noSession : List SessionNode
        noSession =
            ids
                |> List.filter (\id -> id == "")
                |> List.map (sessionNode board units)
    in
    { name = name
    , sessions = withUnits ++ others ++ noSession
    }


sessionNode : Board.Board -> List Board.Unit -> String -> SessionNode
sessionNode board projectUnits id =
    let
        units : List Board.Unit
        units =
            List.filter (\u -> lineId board.running u.session == id) projectUnits

        running : Maybe Board.Running
        running =
            runningAs board.running id
    in
    { id = id
    , label = label id running units
    , waiting = waitingFor board (unique (id :: List.map .session units))
    , units = units
    , status = Maybe.withDefault "" (Maybe.map statusText running)
    , withoutDocket = Maybe.map .docket running == Just "off"
    , inTerminal = Maybe.withDefault False (Maybe.map Board.waitsInTerminal running)
    }


{-| The running session of this current id.
-}
runningAs : List Board.Running -> String -> Maybe Board.Running
runningAs running id =
    List.head (List.filter (\r -> r.session == id) running)


statusText : Board.Running -> String
statusText running =
    if Board.waitsInTerminal running && running.waitingFor /= "" then
        running.status ++ ": " ++ running.waitingFor

    else
        running.status


{-| A running session is named by its session file, any other by its units.
-}
label : String -> Maybe Board.Running -> List Board.Unit -> String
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
waitingFor : Board.Board -> List String -> Int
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
