module TitleTest exposing (suite)

import Board exposing (Status(..))
import Expect
import RichText
import Test exposing (Test, describe, test)
import Title


suite : Test
suite =
    describe "Title.fromBoard"
        [ countsSuite
        , sentSuite
        , blockedSuite
        ]


countsSuite : Test
countsSuite =
    describe "the title counts waiting asks and units blocked on the owner"
        (List.map
            (\{ open, parked, answered, blocked, title } ->
                test (String.fromInt open ++ " open, " ++ String.fromInt parked ++ " parked, " ++ String.fromInt answered ++ " answered, " ++ String.fromInt blocked ++ " blocked is " ++ title) <|
                    \_ ->
                        boardWith
                            (List.repeat open (cardIn Open) ++ List.repeat parked (cardIn Later) ++ List.repeat answered (cardIn Answered))
                            (List.repeat blocked blockedOnYou)
                            |> Title.fromBoard
                            |> Expect.equal title
            )
            [ { open = 0, parked = 0, answered = 0, blocked = 0, title = "docket" }
            , { open = 1, parked = 0, answered = 0, blocked = 0, title = "(1) docket" }
            , { open = 3, parked = 0, answered = 0, blocked = 0, title = "(3) docket" }
            , { open = 2, parked = 1, answered = 0, blocked = 0, title = "(3) docket" }
            , { open = 0, parked = 0, answered = 2, blocked = 0, title = "docket" }
            , { open = 3, parked = 0, answered = 0, blocked = 1, title = "(3, 1 blocked) docket" }
            , { open = 1, parked = 0, answered = 0, blocked = 2, title = "(1, 2 blocked) docket" }
            , { open = 0, parked = 0, answered = 0, blocked = 1, title = "(1 blocked) docket" }
            ]
        )


sentSuite : Test
sentSuite =
    describe "a sent card never counts"
        (List.map
            (\{ open, parked, answered, sent, title } ->
                test (String.fromInt open ++ " open, " ++ String.fromInt parked ++ " parked, " ++ String.fromInt answered ++ " answered, " ++ String.fromInt sent ++ " sent is " ++ title) <|
                    \_ ->
                        boardWith
                            (List.repeat open (cardIn Open) ++ List.repeat parked (cardIn Later) ++ List.repeat answered (cardIn Answered) ++ List.repeat sent (cardIn Sent))
                            []
                            |> Title.fromBoard
                            |> Expect.equal title
            )
            [ { open = 0, parked = 0, answered = 0, sent = 2, title = "docket" }
            , { open = 1, parked = 0, answered = 0, sent = 2, title = "(1) docket" }
            , { open = 1, parked = 1, answered = 1, sent = 2, title = "(2) docket" }
            ]
        )


blockedSuite : Test
blockedSuite =
    describe "only a unit blocked on the owner counts as blocked"
        (List.map
            (\{ name, given, title } ->
                test name <|
                    \_ ->
                        boardWith [ cardIn Open ] [ given ]
                            |> Title.fromBoard
                            |> Expect.equal title
            )
            [ { name = "blocked, waiting on human", given = blockedOnYou, title = "(1, 1 blocked) docket" }
            , { name = "blocked, waiting on human, its session gone", given = { blockedOnYou | stopped = True }, title = "(1) docket" }
            , { name = "blocked until 14:30", given = { blockedOnYou | waitingOn = "", until = "14:30" }, title = "(1) docket" }
            , { name = "working", given = { blockedOnYou | standing = "working", waitingOn = "" }, title = "(1) docket" }
            , { name = "ready to land", given = { blockedOnYou | standing = "done", waitingOn = "" }, title = "(1) docket" }
            ]
        )


boardWith : List Board.Card -> List Board.Unit -> Board.Board
boardWith cards units =
    { notifications = Nothing
    , undo = Nothing
    , seq = 1
    , home = ""
    , prefixes = []
    , units = units
    , sessions = [ { session = "s1", project = "/work/p", cards = cards, waiting = Nothing } ]
    }


cardIn : Board.Status -> Board.Card
cardIn status =
    { id = "c1"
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
    }


blockedOnYou : Board.Unit
blockedOnYou =
    { unit = "dk-1"
    , project = "/work/p"
    , title = "A title"
    , standing = "blocked"
    , step = "a step"
    , waitingOn = "human"
    , until = ""
    , why = "a why"
    , stopped = False
    , branch = ""
    , land = ""
    , leftovers = []
    , session = ""
    , sessionName = ""
    }
