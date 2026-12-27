module LaneHeadingTest exposing (suite)

{-| A lane's heading: the project's path, read from the home folder.
-}

import Board
import Expect
import Fixtures
import Html.Attributes
import Json.Decode as Decode
import Main
import RichText
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (Selector, attribute, exactText)


suite : Test
suite =
    describe "a lane's heading"
        [ test "the mockup board's projects read from the home folder" <|
            \_ ->
                after [ loaded "/home/ba" [ stackIn "/home/ba/workspace/shop", { session = "s2", project = "/home/ba/workspace/blog", cards = [ { card | id = "c4" } ], waiting = Nothing, firstPrompt = Nothing, landing = False, landNote = Nothing, closable = False, removed = False, ended = False, replacedBy = Nothing, idleSince = Nothing, name = Nothing, lastPrompt = Nothing, lastMessageDoc = [], scheduledFor = Nothing, messages = [] } ] ]
                    |> Query.findAll [ part "project" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 2)
                        , Query.index 0 >> Query.has [ exactText "~/workspace/shop" ]
                        , Query.index 1 >> Query.has [ exactText "~/workspace/blog" ]
                        ]
        , describe "shortens only a path under a home folder"
            (List.map headingRow
                [ { name = "a path outside the home folder is whole", home = "/home/ba", project = "/srv/shop", want = "/srv/shop" }
                , { name = "a folder whose name only starts like the home folder is whole", home = "/home/ba", project = "/home/bard", want = "/home/bard" }
                , { name = "the home folder itself is ~", home = "/home/ba", project = "/home/ba", want = "~" }
                , { name = "an empty home folder leaves the path whole", home = "", project = "/srv/shop", want = "/srv/shop" }
                , { name = "a home folder of / leaves the path whole", home = "/", project = "/srv/shop", want = "/srv/shop" }
                , { name = "a home folder ending in / is compared without it", home = "/home/ba/", project = "/home/ba/workspace/shop", want = "~/workspace/shop" }
                ]
            )
        , test "a board whose JSON has no home shows the path whole" <|
            \_ ->
                Decode.decodeString Board.decoder """{"seq":1,"sessions":[{"session":"s1","project":"/home/ba/workspace/shop","cards":[{"id":"c1","source":"story-1","question":"Which port?","options":["8080"],"briefing":"b","recommendation":"8080","why":"w","details":[],"status":"open","answer":""}]}]}"""
                    |> Result.map
                        (\board ->
                            after [ Main.BoardLoaded Nothing (Ok board) ]
                                |> Query.find [ part "project" ]
                                |> Query.has [ exactText "/home/ba/workspace/shop" ]
                        )
                    |> Result.withDefault (Expect.fail "the board did not decode")
        , test "the heading still reads from the home folder after a changes reply" <|
            \_ ->
                after [ loaded "/home/ba" [ stackIn "/home/ba/workspace/shop" ], changed "/home/ba" ]
                    |> Query.find [ part "project" ]
                    |> Query.has [ exactText "~/workspace/shop" ]
        , test "a changes reply's home folder is the one used" <|
            \_ ->
                after [ loaded "" [ stackIn "/home/ba/workspace/shop" ], changed "/home/ba" ]
                    |> Query.find [ part "project" ]
                    |> Query.has [ exactText "~/workspace/shop" ]
        , test "a whole board that differs only in its home folder is drawn" <|
            \_ ->
                after [ loaded "" [ stackIn "/home/ba/workspace/shop" ], loaded "/home/ba" [ stackIn "/home/ba/workspace/shop" ] ]
                    |> Query.find [ part "project" ]
                    |> Query.has [ exactText "~/workspace/shop" ]
        , test "a file link under a shortened project keeps the full path" <|
            \_ ->
                after
                    [ loaded "/home/ba"
                        [ { session = "s1"
                          , project = "/home/ba/workspace/shop"
                          , cards = [ { card | question = "See /home/ba/workspace/shop/web/cart.go:3" } ]
                          , waiting = Nothing
                          , firstPrompt = Nothing
                          , landing = False
                          , landNote = Nothing
                          , closable = False
                          , removed = False
                          , ended = False
                          , replacedBy = Nothing
                          , idleSince = Nothing
                          , name = Nothing
                          , lastPrompt = Nothing
                          , lastMessageDoc = []
                          , scheduledFor = Nothing
                          , messages = []
                          }
                        ]
                    ]
                    |> Expect.all
                        [ Query.find [ part "project" ] >> Query.has [ exactText "~/workspace/shop" ]
                        , Query.find [ part "file-link" ]
                            >> Event.simulate Event.click
                            >> Event.expect (Main.FileOpened "s1" "/home/ba/workspace/shop/web/cart.go" (Just 3))
                        ]
        ]


headingRow : { name : String, home : String, project : String, want : String } -> Test
headingRow row =
    test row.name <|
        \_ ->
            after [ loaded row.home [ stackIn row.project ] ]
                |> Query.find [ part "project" ]
                |> Query.has [ exactText row.want ]


card : Board.Card
card =
    let
        fixture : Board.Card
        fixture =
            Fixtures.card
    in
    { fixture | briefing = "b", briefingDoc = RichText.fromText "b" }


stackIn : String -> Board.Session
stackIn project =
    { session = "s1", project = project, cards = [ card ], waiting = Nothing, firstPrompt = Nothing, landing = False, landNote = Nothing, closable = False, removed = False, ended = False, replacedBy = Nothing, idleSince = Nothing, name = Nothing, lastPrompt = Nothing, lastMessageDoc = [], scheduledFor = Nothing, messages = [] }


loaded : String -> List Board.Session -> Main.Msg
loaded home sessions =
    Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = home, running = [], prefixes = [], units = [], sessions = sessions })


changed : String -> Main.Msg
changed home =
    Main.BoardChanged Nothing { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 2, home = home, running = [], prefixes = [], units = [], sessions = [] }


after : List Main.Msg -> Query.Single Main.Msg
after msgs =
    List.foldl (\msg model -> Main.update msg model |> Tuple.first) Fixtures.fresh msgs
        |> Main.view
        |> Query.fromHtml


part : String -> Selector
part name =
    attribute (Html.Attributes.attribute "data-part" name)
