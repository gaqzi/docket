module WorkTreeTest exposing (suite)

import Board exposing (Status(..))
import Dict exposing (Dict)
import Expect
import Fixtures exposing (unitIn)
import RichText
import Sync
import Test exposing (Test, describe, test)
import Time
import WorkTree


suite : Test
suite =
    describe "WorkTree"
        [ test "a board with no units has no projects" <|
            \_ ->
                WorkTree.build nothingKept (boardOf [] [])
                    |> Expect.equal []
        , test "one unit makes one project holding one session holding that unit" <|
            \_ ->
                WorkTree.build nothingKept (boardOf [ unitIn "docket" "s-1a2b3c4d5e" "dk-1" ] [])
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
                                  , takesMessages = False
                                  , messages = []
                                  , box = Nothing
                                  , idle = Nothing
                                  , removal = Nothing
                                  }
                                ]
                          }
                        ]
        , test "projects are ordered by name whatever the order of their units" <|
            \_ ->
                WorkTree.build nothingKept (boardOf [ unitIn "shop" "s1" "dk-1", unitIn "blog" "s1" "dk-2", unitIn "docket" "s1" "dk-3" ] [])
                    |> List.map .name
                    |> Expect.equal [ "blog", "docket", "shop" ]
        , test "sessions are ordered by where their first unit stands in the board" <|
            \_ ->
                WorkTree.build nothingKept (boardOf [ unitIn "docket" "sb" "dk-1", unitIn "docket" "sa" "dk-2", unitIn "docket" "sb" "dk-3" ] [])
                    |> List.concatMap .sessions
                    |> List.map .id
                    |> Expect.equal [ "sb", "sa" ]
        , test "the no session line comes last in its project even when its unit stands first" <|
            \_ ->
                WorkTree.build nothingKept (boardOf [ unitIn "docket" "" "dk-1", unitIn "docket" "sa" "dk-2" ] [])
                    |> List.concatMap .sessions
                    |> List.map .id
                    |> Expect.equal [ "sa", "" ]
        , test "a session's units keep the board's order" <|
            \_ ->
                WorkTree.build nothingKept (boardOf [ unitIn "docket" "sa" "dk-2", unitIn "docket" "sb" "dk-9", unitIn "docket" "sa" "dk-1", unitIn "docket" "sa" "dk-3" ] [])
                    |> List.concatMap .sessions
                    |> List.map (.units >> List.map .unit)
                    |> Expect.equal [ [ "dk-2", "dk-1", "dk-3" ], [ "dk-9" ] ]
        , test "the same session id in two projects is two session nodes, one in each" <|
            \_ ->
                WorkTree.build nothingKept (boardOf [ unitIn "docket" "sa" "dk-1", unitIn "blog" "sa" "bl-1" ] [])
                    |> List.map (.sessions >> List.map (.units >> List.map .unit))
                    |> Expect.equal [ [ [ "bl-1" ] ], [ [ "dk-1" ] ] ]
        , describe "a session's label"
            (List.map
                (\( name, given, label ) ->
                    test name <|
                        \_ ->
                            WorkTree.build nothingKept (boardOf [ given ] [])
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
                WorkTree.build nothingKept
                    (boardOf [ unitIn "docket" "s1" "dk-1" ]
                        [ sessionWith "s1" [ cardWith "c1" Open, cardWith "c2" Later, cardWith "c3" Answered, cardWith "c4" Sent, cardWith "c5" Open ] ]
                    )
                    |> List.concatMap .sessions
                    |> List.map .waiting
                    |> Expect.equal [ 3 ]
        , test "a session with no board session has none waiting" <|
            \_ ->
                WorkTree.build nothingKept (boardOf [ unitIn "docket" "s1" "dk-1" ] [ sessionWith "s2" [ cardWith "c1" Open ] ])
                    |> List.concatMap .sessions
                    |> List.map .waiting
                    |> Expect.equal [ 0 ]
        , test "the no session line has none waiting" <|
            \_ ->
                WorkTree.build nothingKept (boardOf [ unitIn "docket" "" "dk-1" ] [ sessionWith "" [ cardWith "c1" Open ] ])
                    |> List.concatMap .sessions
                    |> List.map .waiting
                    |> Expect.equal [ 0 ]
        , test "the cards of every board session with the node's id count together" <|
            \_ ->
                WorkTree.build nothingKept
                    (boardOf [ unitIn "docket" "s1" "dk-1" ]
                        [ sessionWith "s1" [ cardWith "c1" Open ], sessionWith "s1" [ cardWith "c2" Later ] ]
                    )
                    |> List.concatMap .sessions
                    |> List.map .waiting
                    |> Expect.equal [ 2 ]
        , runningSuite
        , sessionOnSuite
        , keptSuite
        , idleSuite
        , removedSuite
        , landingSuite
        , attachedSuite
        , placesSuite
        , followBoxesSuite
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
                WorkTree.build nothingKept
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
                                  , takesMessages = False
                                  , messages = []
                                  , box = Nothing
                                  , idle = Nothing
                                  , removal = Nothing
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
                            WorkTree.build nothingKept (runningBoard [ { running | name = name } ] [ named ] [])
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
                            WorkTree.build nothingKept (runningBoard [ { running | status = status, waitingFor = waitingFor } ] [] [])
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
                            WorkTree.build nothingKept (runningBoard [ { running | docket = docket } ] [] [])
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
                WorkTree.build nothingKept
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
                                  , takesMessages = False
                                  , messages = []
                                  , box = Nothing
                                  , idle = Nothing
                                  , removal = Nothing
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
                WorkTree.build nothingKept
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
                                  , takesMessages = False
                                  , messages = []
                                  , box = Nothing
                                  , idle = Nothing
                                  , removal = Nothing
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
                WorkTree.build nothingKept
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
                WorkTree.build nothingKept (runningBoard [ running "s1" "shop", running "s2" "blog" ] [ unitIn "docket" "" "dk-1" ] [])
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
                WorkTree.build nothingKept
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
    { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = units, sessions = sessions }


sessionWith : String -> List Board.Card -> Board.Session
sessionWith id cards =
    { session = id, project = "/work/p", cards = cards, waiting = Nothing, firstPrompt = Nothing, landing = False, landNote = Nothing, closable = False, removed = False, ended = False, replacedBy = Nothing, idleSince = Nothing, name = Nothing, lastPrompt = Nothing, lastMessageDoc = [], scheduledFor = Nothing, messages = [] }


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


keptSuite : Test
keptSuite =
    describe "a session with something to show and no line"
        [ describe "gets a line with no state, named and placed by what the page holds"
            (List.map
                (\( title, extra, want ) ->
                    test title <|
                        \_ ->
                            WorkTree.build extra (boardOf [] [])
                                |> Expect.equal want
                )
                [ ( "for a message only", { nothingKept | messages = [ note ] }, [ { name = "shop", sessions = [ { keptNode | messages = [ note ] } ] } ] )
                , ( "for an open box only", { nothingKept | boxes = [ box ] }, [ { name = "shop", sessions = [ { keptNode | box = Just box } ] } ] )
                , ( "for a message and a box, once", { nothingKept | messages = [ note ], boxes = [ box ] }, [ { name = "shop", sessions = [ { keptNode | messages = [ note ], box = Just box } ] } ] )
                , ( "and none for a place with nothing left to show", { nothingKept | places = Dict.singleton "s1" { name = "Fix fonts", projects = [ "shop" ] } }, [] )
                , ( "and none for a message of the empty id", { nothingKept | messages = [ { note | session = "" } ] }, [] )
                , ( "and none for a box of the empty id", { nothingKept | boxes = [ { box | session = "" } ] }, [] )
                ]
            )
        , describe "stands under the box's project, else its place's, else the message's, else its folder's"
            (List.map
                (\( title, ( extra, folder ), want ) ->
                    test title <|
                        \_ ->
                            WorkTree.build extra (boardOf [] [ sessionIn folder ])
                                |> List.map .name
                                |> Expect.equal [ want ]
                )
                [ ( "the box's first"
                  , ( { messages = [ { note | project = "from-message" } ], boxes = [ { box | project = "from-box" } ], places = placed "from-place", removals = [] }, "/w/from-folder" )
                  , "from-box"
                  )
                , ( "then the place's"
                  , ( { messages = [ { note | project = "from-message" } ], boxes = [], places = placed "from-place", removals = [] }, "/w/from-folder" )
                  , "from-place"
                  )
                , ( "then the message's"
                  , ( { messages = [ { note | project = "from-message" } ], boxes = [], places = Dict.empty, removals = [] }, "/w/from-folder" )
                  , "from-message"
                  )
                , ( "then the base name of the session's folder"
                  , ( { messages = [ boardNote ], boxes = [], places = Dict.empty, removals = [] }, "/w/shop" )
                  , "shop"
                  )
                , ( "or of the repository above .claude/worktrees/"
                  , ( { messages = [ boardNote ], boxes = [], places = Dict.empty, removals = [] }, "/w/shop/.claude/worktrees/agent-1" )
                  , "shop"
                  )
                ]
            )
        , describe "is named by what the page holds, else by the first 8 characters of its id"
            (List.map
                (\( title, ( extra, name ), want ) ->
                    let
                        id : String
                        id =
                            "s-1a2b3c4d5e"

                        held : Board.Session
                        held =
                            sessionWith id []
                    in
                    test title <|
                        \_ ->
                            WorkTree.build extra (boardOf [] [ { held | name = name } ])
                                |> List.concatMap .sessions
                                |> List.map .label
                                |> Expect.equal [ want ]
                )
                [ ( "the box's name"
                  , ( { nothingKept | boxes = [ { box | session = "s-1a2b3c4d5e" } ] }, Nothing )
                  , "Fix fonts"
                  )
                , ( "the place's name"
                  , ( { nothingKept | messages = [ { boardNote | session = "s-1a2b3c4d5e" } ], places = Dict.singleton "s-1a2b3c4d5e" { name = "Fix fonts", projects = [ "shop" ] } }, Nothing )
                  , "Fix fonts"
                  )
                , ( "the message's name"
                  , ( { nothingKept | messages = [ { note | session = "s-1a2b3c4d5e" } ] }, Nothing )
                  , "Fix fonts"
                  )
                , ( "the board session's name"
                  , ( { nothingKept | messages = [ { boardNote | session = "s-1a2b3c4d5e" } ] }, Just "Fix fonts" )
                  , "Fix fonts"
                  )
                , ( "the start of the id"
                  , ( { nothingKept | messages = [ { boardNote | session = "s-1a2b3c4d5e" } ] }, Nothing )
                  , "s-1a2b3c"
                  )
                ]
            )
        , test "is sorted among the lines with no units, by label" <|
            \_ ->
                let
                    namedRunning : String -> String -> Board.Running
                    namedRunning id name =
                        let
                            base : Board.Running
                            base =
                                Fixtures.running id
                        in
                        { base | name = name, project = "shop" }
                in
                WorkTree.build { nothingKept | messages = [ { note | name = "Middle" } ] }
                    (runningBoard [ namedRunning "s2" "Zed", namedRunning "s3" "Alpha" ] [ unitIn "shop" "" "dk-1", unitIn "shop" "s9" "dk-2" ] [])
                    |> List.concatMap .sessions
                    |> List.map .id
                    |> Expect.equal [ "s9", "s3", "s1", "s2", "" ]
        ]


idleSuite : Test
idleSuite =
    describe "a session's idle flag"
        [ test "gives a session that neither runs nor has units a line, named and placed by the board" <|
            \_ ->
                WorkTree.build nothingKept (boardOf [] [ idleFonts ])
                    |> Expect.equal [ { name = "shop", sessions = [ { keptNode | idle = Just idleFonts } ] } ]
        , describe "stands on every line of its session, unless it is not idle"
            (List.map
                (\( title, board, want ) ->
                    test title <|
                        \_ ->
                            WorkTree.build nothingKept board
                                |> List.map (\p -> ( p.name, List.map (\s -> ( s.id, s.idle )) p.sessions ))
                                |> Expect.equal want
                )
                [ ( "one that runs and does not wait"
                  , runningBoard [ fonts ] [] [ idleFonts ]
                  , [ ( "shop", [ ( "s1", Just idleFonts ) ] ) ]
                  )
                , ( "one with units in two projects, on both lines"
                  , boardOf [ unitIn "docket" "s1" "dk-1", unitIn "blog" "s1" "bl-1" ] [ idleFonts ]
                  , [ ( "blog", [ ( "s1", Just idleFonts ) ] ), ( "docket", [ ( "s1", Just idleFonts ) ] ) ]
                  )
                , ( "one with a unit counted as blocked"
                  , runningBoard [ fonts ] [ blockedUnit "s1" ] [ idleFonts ]
                  , [ ( "docket", [ ( "s1", Just idleFonts ) ] ) ]
                  )
                , ( "one that waits in its terminal is not idle"
                  , runningBoard [ { fonts | status = "waiting" } ] [] [ idleFonts ]
                  , [ ( "shop", [ ( "s1", Nothing ) ] ) ]
                  )
                , ( "a flag held for a running session's former id is not on its line and gets no other"
                  , runningBoard [ { fonts | session = "new", formerly = [ "s1" ] } ] [] [ idleFonts ]
                  , [ ( "shop", [ ( "new", Nothing ) ] ) ]
                  )
                , ( "the no session line never has one"
                  , boardOf [ unitIn "docket" "" "dk-1" ] [ { idleFonts | session = "" } ]
                  , [ ( "docket", [ ( "", Nothing ) ] ) ]
                  )
                ]
            )
        ]


removedSuite : Test
removedSuite =
    describe "a session with a remove"
        [ describe "pressed on Work keeps a line though the board no longer holds it"
            (List.map
                (\( title, removal ) ->
                    test title <|
                        \_ ->
                            WorkTree.build { nothingKept | removals = [ removal ] } (boardOf [] [])
                                |> Expect.equal [ { name = "shop", sessions = [ { keptNode | removal = Just removal } ] } ]
                )
                [ ( "while it is pending", removedOnWork )
                , ( "when it is refused", { removedOnWork | unsent = False, refused = Just "disk full" } )
                ]
            )
        , test "pressed on a stack keeps no line" <|
            \_ ->
                WorkTree.build { nothingKept | removals = [ { removedOnWork | onWork = False } ] } (boardOf [] [])
                    |> Expect.equal []
        , describe "stands where the page last held it, else by the remove's folder and name"
            (List.map
                (\( title, extra, want ) ->
                    test title <|
                        \_ ->
                            WorkTree.build { extra | removals = [ { removedOnWork | name = "From remove", project = "/w/from-remove" } ] } (boardOf [] [])
                                |> List.map (\p -> ( p.name, List.map .label p.sessions ))
                                |> Expect.equal [ want ]
                )
                [ ( "the remove's name and the base name of its folder", nothingKept, ( "from-remove", [ "From remove" ] ) )
                , ( "the place's before the remove's"
                  , { nothingKept | places = Dict.singleton "s1" { name = "From place", projects = [ "from-place" ] } }
                  , ( "from-place", [ "From place" ] )
                  )
                , ( "the message's before the remove's"
                  , { nothingKept | messages = [ { note | name = "From message", project = "from-message" } ] }
                  , ( "from-message", [ "From message" ] )
                  )
                ]
            )
        , test "stands under the repository above .claude/worktrees/ in the remove's folder" <|
            \_ ->
                WorkTree.build { nothingKept | removals = [ { removedOnWork | project = "/w/shop/.claude/worktrees/agent-1" } ] } (boardOf [] [])
                    |> List.map .name
                    |> Expect.equal [ "shop" ]
        , describe "shows it on its line only when pressed on Work, and takes no message until docket refuses it"
            (List.map
                (\( title, removal, want ) ->
                    test title <|
                        \_ ->
                            WorkTree.build { nothingKept | removals = [ removal ] }
                                (runningBoard [ { fonts | takesMessages = True } ] [] [])
                                |> List.concatMap .sessions
                                |> List.map (\s -> ( s.removal, s.takesMessages ))
                                |> Expect.equal [ want ]
                )
                [ ( "pending, pressed on Work", removedOnWork, ( Just removedOnWork, False ) )
                , ( "taken by docket, pressed on Work"
                  , { removedOnWork | unsent = False }
                  , ( Just { removedOnWork | unsent = False }, False )
                  )
                , ( "pending, pressed on a stack", { removedOnWork | onWork = False }, ( Nothing, False ) )
                , ( "refused, pressed on Work"
                  , { removedOnWork | unsent = False, refused = Just "disk full" }
                  , ( Just { removedOnWork | unsent = False, refused = Just "disk full" }, True )
                  )
                , ( "refused, pressed on a stack"
                  , { removedOnWork | unsent = False, refused = Just "disk full", onWork = False }
                  , ( Nothing, True )
                  )
                ]
            )
        , test "shows it on both lines of a session in two projects" <|
            \_ ->
                WorkTree.build { nothingKept | removals = [ removedOnWork ] } (boardOf [ unitIn "docket" "s1" "dk-1", unitIn "blog" "s1" "bl-1" ] [])
                    |> List.map (\p -> ( p.name, List.map .removal p.sessions ))
                    |> Expect.equal [ ( "blog", [ Just removedOnWork ] ), ( "docket", [ Just removedOnWork ] ) ]
        ]


landingSuite : Test
landingSuite =
    describe "a session docket started that neither runs nor has units"
        (List.map
            (\( title, session, want ) ->
                test title <|
                    \_ ->
                        WorkTree.build nothingKept (boardOf [] [ session ])
                            |> List.concatMap (\p -> List.map (\s -> ( p.name, s.label )) p.sessions)
                            |> Expect.equal want
            )
            [ ( "gets a line for a land note", { startedFonts | landNote = Just "landed" }, [ ( "shop", "Fix fonts" ) ] )
            , ( "gets a line while landing with no note yet", { startedFonts | landing = True }, [ ( "shop", "Fix fonts" ) ] )
            , ( "gets a line while its tab can be closed", { startedFonts | closable = True }, [ ( "shop", "Fix fonts" ) ] )
            , ( "gets a line for a note while it has an open thread", { startedFonts | landNote = Just "landed", cards = [ cardWith "c1" Board.Open ] }, [ ( "shop", "Fix fonts" ) ] )
            , ( "gets none for being ended only", { startedFonts | ended = True }, [] )
            , ( "gets none for being replaced only", { startedFonts | replacedBy = Just "s2" }, [] )
            ]
        )


attachedSuite : Test
attachedSuite =
    describe "messages and boxes on the lines there are"
        [ test "a running line holds its messages beside its status, waiting threads and units" <|
            \_ ->
                let
                    base : Board.Running
                    base =
                        Fixtures.running "s1"
                in
                WorkTree.build { nothingKept | messages = [ note ] }
                    (runningBoard [ { base | name = "Fix fonts", status = "waiting", takesMessages = True } ]
                        [ unitIn "docket" "s1" "dk-1" ]
                        [ sessionWith "s1" [ cardWith "c1" Open ] ]
                    )
                    |> Expect.equal
                        [ { name = "docket"
                          , sessions =
                                [ { id = "s1"
                                  , label = "Fix fonts"
                                  , waiting = 1
                                  , units = [ unitIn "docket" "s1" "dk-1" ]
                                  , status = "waiting"
                                  , withoutDocket = False
                                  , inTerminal = True
                                  , takesMessages = True
                                  , messages = [ note ]
                                  , box = Nothing
                                  , idle = Nothing
                                  , removal = Nothing
                                  }
                                ]
                          }
                        ]
        , test "a session with units that no longer runs holds its messages on that line, takes none and gets no other" <|
            \_ ->
                WorkTree.build { nothingKept | messages = [ note ] } (boardOf [ unitIn "docket" "s1" "dk-1" ] [])
                    |> List.concatMap .sessions
                    |> List.map (\s -> ( s.id, s.takesMessages, s.messages ))
                    |> Expect.equal [ ( "s1", False, [ note ] ) ]
        , test "a session with lines in two projects shows its messages under both" <|
            \_ ->
                WorkTree.build { nothingKept | messages = [ note ] } (boardOf [ unitIn "docket" "s1" "dk-1", unitIn "blog" "s1" "bl-1" ] [])
                    |> List.map (\p -> ( p.name, List.map .messages p.sessions ))
                    |> Expect.equal [ ( "blog", [ [ note ] ] ), ( "docket", [ [ note ] ] ) ]
        , test "a former id's messages stand on the running line, which keeps its status and button" <|
            \_ ->
                let
                    base : Board.Running
                    base =
                        Fixtures.running "new"

                    old : Sync.SessionMessage
                    old =
                        { boardNote | session = "old" }
                in
                WorkTree.build { nothingKept | messages = [ old ] }
                    (runningBoard [ { base | formerly = [ "old" ], takesMessages = True } ] [] [])
                    |> List.concatMap .sessions
                    |> List.map (\s -> ( ( s.id, s.status ), s.takesMessages, s.messages ))
                    |> Expect.equal [ ( ( "new", "idle" ), True, [ old ] ) ]
        , describe "a box shows under its project's line, or under the other when that line has gone"
            (List.map
                (\( title, project, want ) ->
                    test title <|
                        \_ ->
                            WorkTree.build { nothingKept | boxes = [ { box | project = project } ] }
                                (boardOf [ unitIn "docket" "s1" "dk-1", unitIn "blog" "s1" "bl-1" ] [])
                                |> List.map (\p -> ( p.name, List.map (.box >> Maybe.map .key) p.sessions ))
                                |> Expect.equal want
                )
                [ ( "under the line of its project", "docket", [ ( "blog", [ Nothing ] ), ( "docket", [ Just "s1" ] ) ] )
                , ( "under the line of its project, the other one", "blog", [ ( "blog", [ Just "s1" ] ), ( "docket", [ Nothing ] ) ] )
                ]
            )
        , test "a box whose project has no line of its session shows on the session's line" <|
            \_ ->
                WorkTree.build { nothingKept | boxes = [ box ] } (boardOf [ unitIn "docket" "s1" "dk-1" ] [])
                    |> List.map (\p -> ( p.name, List.map .box p.sessions ))
                    |> Expect.equal [ ( "docket", [ Just box ] ) ]
        , describe "a line takes messages when its running line does, and not while its box is open"
            (List.map
                (\( title, ( takesMessages, boxes ), want ) ->
                    test title <|
                        \_ ->
                            let
                                base : Board.Running
                                base =
                                    Fixtures.running "s1"
                            in
                            WorkTree.build { nothingKept | boxes = boxes }
                                (runningBoard [ { base | takesMessages = takesMessages } ] [] [])
                                |> List.concatMap .sessions
                                |> List.map .takesMessages
                                |> Expect.equal [ want ]
                )
                [ ( "one that takes them", ( True, [] ), True )
                , ( "one that takes none", ( False, [] ), False )
                , ( "one that takes them, with its box open", ( True, [ box ] ), False )
                ]
            )
        ]


placesSuite : Test
placesSuite =
    describe "WorkTree.places, what the page last showed of each session"
        (List.map
            (\( title, ( board, before ), want ) ->
                test title <|
                    \_ ->
                        WorkTree.places board before
                            |> Expect.equal (Dict.fromList want)
            )
            [ ( "a running session is kept under its name and project"
              , ( runningBoard [ fonts ] [] [], Dict.empty )
              , [ ( "s1", { name = "Fix fonts", projects = [ "shop" ] } ) ]
              )
            , ( "its former ids are kept alike"
              , ( runningBoard [ { fonts | formerly = [ "s0" ] } ] [] [], Dict.empty )
              , [ ( "s0", { name = "Fix fonts", projects = [ "shop" ] } ), ( "s1", { name = "Fix fonts", projects = [ "shop" ] } ) ]
              )
            , ( "a session with units in two projects is kept under both"
              , ( runningBoard [ fonts ] [ unitIn "docket" "s1" "dk-1", unitIn "blog" "s1" "bl-1" ] [], Dict.empty )
              , [ ( "s1", { name = "Fix fonts", projects = [ "blog", "docket" ] } ) ]
              )
            , ( "a newer board replaces what was kept"
              , ( runningBoard [ fonts ] [] [], Dict.singleton "s1" { name = "Old name", projects = [ "blog" ] } )
              , [ ( "s1", { name = "Fix fonts", projects = [ "shop" ] } ) ]
              )
            , ( "a session that does not run is kept under its units' projects and name"
              , ( boardOf [ unitNamed "docket" "Fix fonts", unitNamed "blog" "Fix fonts" ] [], Dict.empty )
              , [ ( "s1", { name = "Fix fonts", projects = [ "blog", "docket" ] } ) ]
              )
            , ( "one that does not run, its units without a name, keeps the name kept before"
              , ( boardOf [ unitNamed "blog" "" ] [], Dict.singleton "s1" { name = "Fix fonts", projects = [ "shop" ] } )
              , [ ( "s1", { name = "Fix fonts", projects = [ "blog" ] } ) ]
              )
            , ( "one that does not run, its units without a name and none kept, has no name"
              , ( boardOf [ unitNamed "blog" "" ] [], Dict.empty )
              , [ ( "s1", { name = "", projects = [ "blog" ] } ) ]
              )
            , ( "a session gone from the board keeps what was last shown"
              , ( boardOf [] [], Dict.singleton "s1" { name = "Fix fonts", projects = [ "shop" ] } )
              , [ ( "s1", { name = "Fix fonts", projects = [ "shop" ] } ) ]
              )
            ]
        )


{-| A unit of s1 in the project, recorded with the session name.
-}
unitNamed : String -> String -> Board.Unit
unitNamed project name =
    let
        u : Board.Unit
        u =
            unitIn project "s1" ("u-" ++ project)
    in
    { u | sessionName = name }


followBoxesSuite : Test
followBoxesSuite =
    describe "WorkTree.followBoxes"
        (List.map
            (\( title, boxes, want ) ->
                test title <|
                    \_ ->
                        let
                            base : Board.Running
                            base =
                                Fixtures.running "new"
                        in
                        WorkTree.followBoxes [ { base | formerly = [ "old" ] } ] boxes
                            |> Expect.equal want
            )
            [ ( "a box of a former id goes to the running id, its key unchanged"
              , [ { box | key = "old", session = "old" } ]
              , [ { box | key = "old", session = "new" } ]
              )
            , ( "a box of another session stays", [ box ], [ box ] )
            , ( "two boxes of one session become the first, with both texts on a line each"
              , [ { box | key = "old", session = "old", text = "one" }, { box | key = "new", session = "new", text = "two" } ]
              , [ { box | key = "old", session = "new", text = "one\ntwo" } ]
              )
            ]
        )


nothingKept : WorkTree.Extra
nothingKept =
    { messages = [], boxes = [], places = Dict.empty, removals = [] }


note : Sync.SessionMessage
note =
    { session = "s1", name = "Fix fonts", project = "shop", text = "Continue", state = Sync.NotPickedUp }


{-| A message as the board gives it, with no name or project.
-}
boardNote : Sync.SessionMessage
boardNote =
    { note | name = "", project = "" }


box : WorkTree.Box
box =
    { key = "s1", session = "s1", name = "Fix fonts", project = "shop", text = "half" }


keptNode : WorkTree.SessionNode
keptNode =
    { id = "s1"
    , label = "Fix fonts"
    , waiting = 0
    , units = []
    , status = ""
    , withoutDocket = False
    , inTerminal = False
    , takesMessages = False
    , messages = []
    , box = Nothing
    , idle = Nothing
    , removal = Nothing
    }


placed : String -> Dict String WorkTree.Place
placed project =
    Dict.singleton "s1" { name = "Fix fonts", projects = [ project ] }


sessionIn : String -> Board.Session
sessionIn folder =
    let
        held : Board.Session
        held =
            sessionWith "s1" []
    in
    { held | project = folder }


idleFonts : Board.Session
idleFonts =
    let
        held : Board.Session
        held =
            sessionIn "/w/shop"
    in
    { held | name = Just "Fix fonts", idleSince = Just (Time.millisToPosix 1798281720000) }


startedFonts : Board.Session
startedFonts =
    let
        held : Board.Session
        held =
            sessionIn "/w/shop"
    in
    { held | name = Just "Fix fonts", firstPrompt = Just "fix it" }


blockedUnit : String -> Board.Unit
blockedUnit session =
    let
        u : Board.Unit
        u =
            unitIn "docket" session "dk-1"
    in
    { u | standing = "blocked", waitingOn = "human" }


{-| A pending remove of s1, pressed on the Work tab.
-}
removedOnWork : Sync.Removal
removedOnWork =
    { session = "s1", name = "Fix fonts", project = "/w/shop", unsent = True, refused = Nothing, onWork = True }


fonts : Board.Running
fonts =
    let
        base : Board.Running
        base =
            Fixtures.running "s1"
    in
    { base | name = "Fix fonts", project = "shop" }
