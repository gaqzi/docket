module Threads.LaneHeadingTest exposing (suite)

{-| A project's heading: the project's path, read from the home folder.
-}

import Expect
import Fixtures exposing (emptyBoard, emptySession)
import Json.Decode as Decode
import Kit.RichText as RichText
import Page.Modals as Modals
import Page.Page as Page
import State.Snapshot as Snapshot
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (exactText)
import TestPage exposing (apply, viewing)
import TestQuery exposing (dataPart)


suite : Test
suite =
    describe "a lane's heading"
        [ test "the mockup board's projects read from the home folder" <|
            \_ ->
                viewingAfter [ loaded "/home/ba" [ stackIn "/home/ba/workspace/shop", { emptySession | session = "s2", project = "/home/ba/workspace/blog", cards = [ { card | id = "c4" } ] } ] ]
                    |> Query.findAll [ dataPart "project" ]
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
                Decode.decodeString Snapshot.decoder """{"seq":1,"sessions":[{"session":"s1","project":"/home/ba/workspace/shop","cards":[{"id":"c1","source":"story-1","question":"Which port?","options":["8080"],"briefing":"b","recommendation":"8080","why":"w","details":[],"status":"open","answer":""}]}]}"""
                    |> Result.map
                        (\board ->
                            viewingAfter [ TestPage.boardLoaded board ]
                                |> Query.find [ dataPart "project" ]
                                |> Query.has [ exactText "/home/ba/workspace/shop" ]
                        )
                    |> Result.withDefault (Expect.fail "the board did not decode")
        , test "the heading still reads from the home folder after a changes reply" <|
            \_ ->
                viewingAfter [ loaded "/home/ba" [ stackIn "/home/ba/workspace/shop" ], changed "/home/ba" ]
                    |> Query.find [ dataPart "project" ]
                    |> Query.has [ exactText "~/workspace/shop" ]
        , test "a changes reply's home folder is the one used" <|
            \_ ->
                viewingAfter [ loaded "" [ stackIn "/home/ba/workspace/shop" ], changed "/home/ba" ]
                    |> Query.find [ dataPart "project" ]
                    |> Query.has [ exactText "~/workspace/shop" ]
        , test "a whole board that differs only in its home folder is drawn" <|
            \_ ->
                viewingAfter [ loaded "" [ stackIn "/home/ba/workspace/shop" ], loaded "/home/ba" [ stackIn "/home/ba/workspace/shop" ] ]
                    |> Query.find [ dataPart "project" ]
                    |> Query.has [ exactText "~/workspace/shop" ]
        , test "a file link under a shortened project keeps the full path" <|
            \_ ->
                viewingAfter
                    [ loaded "/home/ba"
                        [ { emptySession
                            | session = "s1"
                            , project = "/home/ba/workspace/shop"
                            , cards = [ { card | question = "See /home/ba/workspace/shop/web/cart.go:3" } ]
                          }
                        ]
                    ]
                    |> Expect.all
                        [ Query.find [ dataPart "project" ] >> Query.has [ exactText "~/workspace/shop" ]
                        , Query.find [ dataPart "file-link" ]
                            >> Event.simulate Event.click
                            >> Event.expect (Page.ModalsMsg (Modals.FileOpened "s1" "/home/ba/workspace/shop/web/cart.go" (Just 3)))
                        ]
        ]


headingRow : { name : String, home : String, project : String, want : String } -> Test
headingRow row =
    test row.name <|
        \_ ->
            viewingAfter [ loaded row.home [ stackIn row.project ] ]
                |> Query.find [ dataPart "project" ]
                |> Query.has [ exactText row.want ]


card : Snapshot.Card
card =
    let
        fixture : Snapshot.Card
        fixture =
            Fixtures.card
    in
    { fixture | briefing = "b", briefingDoc = RichText.fromText "b" }


stackIn : String -> Snapshot.Session
stackIn project =
    { emptySession | session = "s1", project = project, cards = [ card ] }


loaded : String -> List Snapshot.Session -> Page.Msg
loaded home sessions =
    TestPage.boardLoaded { emptyBoard | home = home, sessions = sessions }


changed : String -> Page.Msg
changed home =
    TestPage.boardChanged { emptyBoard | seq = 2, home = home }


viewingAfter : List Page.Msg -> Query.Single Page.Msg
viewingAfter msgs =
    apply msgs TestPage.fresh
        |> viewing
