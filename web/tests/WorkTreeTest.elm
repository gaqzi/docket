module WorkTreeTest exposing (suite)

import Board exposing (Status(..))
import Expect
import Fixtures exposing (unitIn)
import RichText
import Test exposing (Test, describe, test)
import WorkTree


suite : Test
suite =
    describe "WorkTree.build"
        [ test "a board with no units has no projects" <|
            \_ ->
                WorkTree.build (boardOf [] [])
                    |> Expect.equal []
        , test "one unit makes one project holding one session holding that unit" <|
            \_ ->
                WorkTree.build (boardOf [ unitIn "docket" "s-1a2b3c4d5e" "dk-1" ] [])
                    |> Expect.equal
                        [ { name = "docket"
                          , sessions =
                                [ { id = "s-1a2b3c4d5e"
                                  , label = "s-1a2b3c"
                                  , waiting = 0
                                  , units = [ unitIn "docket" "s-1a2b3c4d5e" "dk-1" ]
                                  , status = ""
                                  , withoutDocket = False
                                  , inTerminal = False
                                  }
                                ]
                          }
                        ]
        , test "projects are ordered by name whatever the order of their units" <|
            \_ ->
                WorkTree.build (boardOf [ unitIn "shop" "s1" "dk-1", unitIn "blog" "s1" "dk-2", unitIn "docket" "s1" "dk-3" ] [])
                    |> List.map .name
                    |> Expect.equal [ "blog", "docket", "shop" ]
        , test "sessions are ordered by where their first unit stands in the board" <|
            \_ ->
                WorkTree.build (boardOf [ unitIn "docket" "sb" "dk-1", unitIn "docket" "sa" "dk-2", unitIn "docket" "sb" "dk-3" ] [])
                    |> List.concatMap .sessions
                    |> List.map .id
                    |> Expect.equal [ "sb", "sa" ]
        , test "the no session line comes last in its project even when its unit stands first" <|
            \_ ->
                WorkTree.build (boardOf [ unitIn "docket" "" "dk-1", unitIn "docket" "sa" "dk-2" ] [])
                    |> List.concatMap .sessions
                    |> List.map .id
                    |> Expect.equal [ "sa", "" ]
        , test "a session's units keep the board's order" <|
            \_ ->
                WorkTree.build (boardOf [ unitIn "docket" "sa" "dk-2", unitIn "docket" "sb" "dk-9", unitIn "docket" "sa" "dk-1", unitIn "docket" "sa" "dk-3" ] [])
                    |> List.concatMap .sessions
                    |> List.map (.units >> List.map .unit)
                    |> Expect.equal [ [ "dk-2", "dk-1", "dk-3" ], [ "dk-9" ] ]
        , test "the same session id in two projects is two session nodes, one in each" <|
            \_ ->
                WorkTree.build (boardOf [ unitIn "docket" "sa" "dk-1", unitIn "blog" "sa" "bl-1" ] [])
                    |> List.map (.sessions >> List.map (.units >> List.map .unit))
                    |> Expect.equal [ [ [ "bl-1" ] ], [ [ "dk-1" ] ] ]
        , describe "a session's label"
            (List.map
                (\( name, given, label ) ->
                    test name <|
                        \_ ->
                            WorkTree.build (boardOf [ given ] [])
                                |> List.concatMap .sessions
                                |> List.map .label
                                |> Expect.equal [ label ]
                )
                [ ( "is its sessionName when it has one", named, "Docket dispatch" )
                , ( "is the first 8 characters of its id when it has no name", unitIn "docket" "s-9f8e7d6c5b" "dk-1", "s-9f8e7d" )
                , ( "is the whole id when the id is shorter than 8 characters", unitIn "docket" "s-1" "dk-1", "s-1" )
                , ( "is no session when the id is empty", unitIn "docket" "" "dk-1", "no session" )
                ]
            )
        , test "a session's waiting count is its open and parked cards, and not its answered or sent ones" <|
            \_ ->
                WorkTree.build
                    (boardOf [ unitIn "docket" "s1" "dk-1" ]
                        [ sessionWith "s1" [ cardWith "c1" Open, cardWith "c2" Later, cardWith "c3" Answered, cardWith "c4" Sent, cardWith "c5" Open ] ]
                    )
                    |> List.concatMap .sessions
                    |> List.map .waiting
                    |> Expect.equal [ 3 ]
        , test "a session with no board session has none waiting" <|
            \_ ->
                WorkTree.build (boardOf [ unitIn "docket" "s1" "dk-1" ] [ sessionWith "s2" [ cardWith "c1" Open ] ])
                    |> List.concatMap .sessions
                    |> List.map .waiting
                    |> Expect.equal [ 0 ]
        , test "the no session line has none waiting" <|
            \_ ->
                WorkTree.build (boardOf [ unitIn "docket" "" "dk-1" ] [ sessionWith "" [ cardWith "c1" Open ] ])
                    |> List.concatMap .sessions
                    |> List.map .waiting
                    |> Expect.equal [ 0 ]
        , test "the cards of every board session with the node's id count together" <|
            \_ ->
                WorkTree.build
                    (boardOf [ unitIn "docket" "s1" "dk-1" ]
                        [ sessionWith "s1" [ cardWith "c1" Open ], sessionWith "s1" [ cardWith "c2" Later ] ]
                    )
                    |> List.concatMap .sessions
                    |> List.map .waiting
                    |> Expect.equal [ 2 ]
        , runningSuite
        , sessionOnSuite
        ]


sessionOnSuite : Test
sessionOnSuite =
    describe "WorkTree.sessionOn, the running session on project alpha's al-1"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        WorkTree.sessionOn (runningBoard row.running row.units []) "alpha" "al-1"
                            |> Expect.equal row.want
            )
            [ { name = "a running session recorded on the bead is given with its name"
              , running = [ cartDispatch ]
              , units = [ unitIn "alpha" "S1" "al-1" ]
              , want = Just { session = "S1", label = "Cart dispatch" }
              }
            , { name = "a record of an id the session had before gives its current id"
              , running = [ { cartDispatch | formerly = [ "S0" ] } ]
              , units = [ unitIn "alpha" "S0" "al-1" ]
              , want = Just { session = "S1", label = "Cart dispatch" }
              }
            , { name = "a running session with no name is labelled by the first 8 characters of its id, whatever its record calls it"
              , running = [ Fixtures.running "1a2b3c4d-5e6f" ]
              , units = [ recordedAs "Old name" (unitIn "alpha" "1a2b3c4d-5e6f" "al-1") ]
              , want = Just { session = "1a2b3c4d-5e6f", label = "1a2b3c4d" }
              }
            , { name = "a session that no longer runs is not given, though its record names it"
              , running = []
              , units = [ recordedAs "Cart dispatch" (unitIn "alpha" "S1" "al-1") ]
              , want = Nothing
              }
            , { name = "with no unit of the bead there is none"
              , running = [ cartDispatch ]
              , units = []
              , want = Nothing
              }
            , { name = "a unit of the same id in another project does not count"
              , running = [ cartDispatch ]
              , units = [ unitIn "beta" "S1" "al-1" ]
              , want = Nothing
              }
            , { name = "a unit of the bead's epic does not count"
              , running = [ cartDispatch ]
              , units = [ unitIn "alpha" "S1" "al-9" ]
              , want = Nothing
              }
            , { name = "a unit with no session gives none"
              , running = [ cartDispatch ]
              , units = [ unitIn "alpha" "" "al-1" ]
              , want = Nothing
              }
            , { name = "of two units of the bead the first in the board's order counts"
              , running = [ Fixtures.running "S2", cartDispatch ]
              , units = [ unitIn "alpha" "S1" "al-1", unitIn "alpha" "S2" "al-1" ]
              , want = Just { session = "S1", label = "Cart dispatch" }
              }
            , { name = "when the first unit's session does not run, a later unit's is not given"
              , running = [ cartDispatch ]
              , units = [ unitIn "alpha" "S2" "al-1", unitIn "alpha" "S1" "al-1" ]
              , want = Nothing
              }
            ]
        )


cartDispatch : Board.Running
cartDispatch =
    let
        base : Board.Running
        base =
            Fixtures.running "S1"
    in
    { base | name = "Cart dispatch" }


recordedAs : String -> Board.Unit -> Board.Unit
recordedAs name u =
    { u | sessionName = name }


runningSuite : Test
runningSuite =
    describe "the board's running sessions"
        [ test "a running session with no unit has a line in its project, with its status and waiting threads" <|
            \_ ->
                let
                    running : Board.Running
                    running =
                        Fixtures.running "s2"
                in
                WorkTree.build
                    (runningBoard [ { running | name = "Plan the backlog" } ]
                        []
                        [ sessionWith "s2" [ cardWith "c1" Open, cardWith "c2" Later ] ]
                    )
                    |> Expect.equal
                        [ { name = "docket"
                          , sessions =
                                [ { id = "s2"
                                  , label = "Plan the backlog"
                                  , waiting = 2
                                  , units = []
                                  , status = "idle"
                                  , withoutDocket = False
                                  , inTerminal = False
                                  }
                                ]
                          }
                        ]
        , describe "a running session's line is labelled, whatever its unit calls it"
            (List.map
                (\( title, name, label ) ->
                    test title <|
                        \_ ->
                            let
                                running : Board.Running
                                running =
                                    Fixtures.running "s-1a2b3c4d5e"
                            in
                            WorkTree.build (runningBoard [ { running | name = name } ] [ named ] [])
                                |> List.concatMap .sessions
                                |> List.map .label
                                |> Expect.equal [ label ]
                )
                [ ( "with its running name when it has one", "Fix fonts", "Fix fonts" )
                , ( "with the first 8 characters of its id when it has no name", "", "s-1a2b3c" )
                ]
            )
        , describe "a line's status, and whether it waits in its terminal"
            (List.map
                (\( title, ( status, waitingFor ), want ) ->
                    test title <|
                        \_ ->
                            let
                                running : Board.Running
                                running =
                                    Fixtures.running "s1"
                            in
                            WorkTree.build (runningBoard [ { running | status = status, waitingFor = waitingFor } ] [] [])
                                |> List.concatMap .sessions
                                |> List.map (\s -> ( s.status, s.inTerminal ))
                                |> Expect.equal [ want ]
                )
                [ ( "busy is shown as written", ( "busy", "" ), ( "busy", False ) )
                , ( "a status docket does not know is shown as written", ( "shell", "" ), ( "shell", False ) )
                , ( "no status shows none", ( "", "" ), ( "", False ) )
                , ( "waiting with a reason says what for", ( "waiting", "permission prompt" ), ( "waiting: permission prompt", True ) )
                , ( "waiting with no reason says waiting", ( "waiting", "" ), ( "waiting", True ) )
                ]
            )
        , describe "only docket off is marked without docket"
            (List.map
                (\( title, docket, want ) ->
                    test title <|
                        \_ ->
                            let
                                running : Board.Running
                                running =
                                    Fixtures.running "s1"
                            in
                            WorkTree.build (runningBoard [ { running | docket = docket } ] [] [])
                                |> List.concatMap .sessions
                                |> List.map .withoutDocket
                                |> Expect.equal [ want ]
                )
                [ ( "off is marked", "off", True )
                , ( "on is not", "on", False )
                , ( "unknown is not", "unknown", False )
                ]
            )
        , test "units under a running session's id and former id show on its one line, which counts the threads of the ids shown" <|
            \_ ->
                let
                    running : Board.Running
                    running =
                        Fixtures.running "new"
                in
                WorkTree.build
                    (runningBoard [ { running | formerly = [ "old", "older" ], name = "Docket dispatch" } ]
                        [ unitIn "docket" "old" "dk-1", unitIn "docket" "new" "dk-2" ]
                        [ sessionWith "new" [ cardWith "c1" Open ]
                        , sessionWith "old" [ cardWith "c2" Later ]
                        , sessionWith "older" [ cardWith "c3" Open ]
                        ]
                    )
                    |> Expect.equal
                        [ { name = "docket"
                          , sessions =
                                [ { id = "new"
                                  , label = "Docket dispatch"
                                  , waiting = 2
                                  , units = [ unitIn "docket" "old" "dk-1", unitIn "docket" "new" "dk-2" ]
                                  , status = "idle"
                                  , withoutDocket = False
                                  , inTerminal = False
                                  }
                                ]
                          }
                        ]
        , test "a unit recorded only under a running session's former id shows on its one line" <|
            \_ ->
                let
                    running : Board.Running
                    running =
                        Fixtures.running "new"
                in
                WorkTree.build
                    (runningBoard [ { running | formerly = [ "old" ], name = "Docket dispatch" } ]
                        [ unitIn "docket" "old" "dk-1" ]
                        []
                    )
                    |> Expect.equal
                        [ { name = "docket"
                          , sessions =
                                [ { id = "new"
                                  , label = "Docket dispatch"
                                  , waiting = 0
                                  , units = [ unitIn "docket" "old" "dk-1" ]
                                  , status = "idle"
                                  , withoutDocket = False
                                  , inTerminal = False
                                  }
                                ]
                          }
                        ]
        , test "a session with units in two projects has a line in each, with its state and mark, and none in its running project" <|
            \_ ->
                let
                    running : Board.Running
                    running =
                        Fixtures.running "s1"
                in
                WorkTree.build
                    (runningBoard [ { running | project = "shop", status = "waiting", docket = "off" } ]
                        [ unitIn "docket" "s1" "dk-1", unitIn "blog" "s1" "bl-1" ]
                        []
                    )
                    |> List.map (\p -> ( p.name, List.map (\s -> ( s.status, s.withoutDocket, s.inTerminal )) p.sessions ))
                    |> Expect.equal
                        [ ( "blog", [ ( "waiting", True, True ) ] )
                        , ( "docket", [ ( "waiting", True, True ) ] )
                        ]
        , test "projects of units and of running sessions are ordered together by name" <|
            \_ ->
                let
                    running : String -> String -> Board.Running
                    running id project =
                        let
                            base : Board.Running
                            base =
                                Fixtures.running id
                        in
                        { base | project = project }
                in
                WorkTree.build (runningBoard [ running "s1" "shop", running "s2" "blog" ] [ unitIn "docket" "" "dk-1" ] [])
                    |> List.map .name
                    |> Expect.equal [ "blog", "docket", "shop" ]
        , test "sessions with units come first in the board's order, then the rest by label and id, then no session" <|
            \_ ->
                let
                    running : String -> String -> Board.Running
                    running id name =
                        let
                            base : Board.Running
                            base =
                                Fixtures.running id
                        in
                        { base | name = name }
                in
                WorkTree.build
                    (runningBoard
                        [ running "i1" "alpha"
                        , running "i4" "alpha"
                        , running "i3" "beta"
                        , running "i2" "Zed"
                        , running "sa" "aaa"
                        , running "sb" "zzz"
                        ]
                        [ unitIn "docket" "" "dk-1", unitIn "docket" "sb" "dk-2", unitIn "docket" "sa" "dk-3" ]
                        []
                    )
                    |> List.concatMap .sessions
                    |> List.map .id
                    |> Expect.equal [ "sb", "sa", "i2", "i1", "i4", "i3", "" ]
        ]


named : Board.Unit
named =
    let
        u : Board.Unit
        u =
            unitIn "docket" "s-1a2b3c4d5e" "dk-1"
    in
    { u | sessionName = "Docket dispatch" }


runningBoard : List Board.Running -> List Board.Unit -> List Board.Session -> Board.Board
runningBoard running units sessions =
    let
        board : Board.Board
        board =
            boardOf units sessions
    in
    { board | running = running }


boardOf : List Board.Unit -> List Board.Session -> Board.Board
boardOf units sessions =
    { notifications = Nothing, undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = units, sessions = sessions }


sessionWith : String -> List Board.Card -> Board.Session
sessionWith id cards =
    { session = id, project = "/work/p", cards = cards, waiting = Nothing, firstPrompt = Nothing, landing = False, landNote = Nothing, closable = False, removed = False, ended = False, replacedBy = Nothing, idleSince = Nothing, name = Nothing, lastPrompt = Nothing, lastMessageDoc = [] }


cardWith : String -> Board.Status -> Board.Card
cardWith id status =
    { id = id
    , source = "story-1"
    , briefing = "the server story"
    , briefingDoc = RichText.fromText "the server story"
    , question = "Which port?"
    , options = [ "8080", "9090" ]
    , recommendation = "Use 8080"
    , why = "It is free on every machine."
    , whyDoc = RichText.fromText "It is free on every machine."
    , details = []
    , status = status
    , answer = ""
    , kind = ""
    , follows = Nothing
    }
