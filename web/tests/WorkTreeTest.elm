module WorkTreeTest exposing (suite)

import Board exposing (Status(..))
import Expect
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
        ]


named : Board.Unit
named =
    let
        u : Board.Unit
        u =
            unitIn "docket" "s-1a2b3c4d5e" "dk-1"
    in
    { u | sessionName = "Docket dispatch" }


boardOf : List Board.Unit -> List Board.Session -> Board.Board
boardOf units sessions =
    { notifications = Nothing, undo = Nothing, seq = 1, home = "", prefixes = [], units = units, sessions = sessions }


unitIn : String -> String -> String -> Board.Unit
unitIn project session id =
    { unit = id
    , project = project
    , title = "A title"
    , standing = "working"
    , step = "a step"
    , waitingOn = ""
    , until = ""
    , why = "a why"
    , stopped = False
    , branch = ""
    , land = ""
    , leftovers = []
    , session = session
    , sessionName = ""
    }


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
