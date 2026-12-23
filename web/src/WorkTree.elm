module WorkTree exposing (Project, SessionNode, build)

{-| The Work section's tree: projects, then the sessions that run units in
them, then those units.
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
    }


{-| Group the board's units by project name, then by session. Projects are
ordered by name; a project's sessions by where their first unit stands in the
board, with the "no session" line last; a session's units keep the board's order.
-}
build : Board.Board -> List Project
build board =
    board.units
        |> List.map .project
        |> unique
        |> List.sort
        |> List.map (projectNode board)


projectNode : Board.Board -> String -> Project
projectNode board name =
    let
        units : List Board.Unit
        units =
            List.filter (\u -> u.project == name) board.units

        ids : List String
        ids =
            unique (List.map .session units)

        ordered : List String
        ordered =
            List.filter (\id -> id /= "") ids ++ List.filter (\id -> id == "") ids
    in
    { name = name
    , sessions = List.map (sessionNode board units) ordered
    }


sessionNode : Board.Board -> List Board.Unit -> String -> SessionNode
sessionNode board projectUnits id =
    let
        units : List Board.Unit
        units =
            List.filter (\u -> u.session == id) projectUnits
    in
    { id = id
    , label = label id units
    , waiting = waitingFor board id
    , units = units
    }


label : String -> List Board.Unit -> String
label id units =
    case List.filter (\u -> u.sessionName /= "") units of
        u :: _ ->
            u.sessionName

        [] ->
            if id == "" then
                "no session"

            else
                String.left 8 id


waitingFor : Board.Board -> String -> Int
waitingFor board id =
    if id == "" then
        0

    else
        board.sessions
            |> List.filter (\s -> s.session == id)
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
