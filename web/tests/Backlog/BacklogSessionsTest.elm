module Backlog.BacklogSessionsTest exposing (suite)

import Backlog.BacklogFixtures exposing (Follower(..), busyBoard, followsTitle, item, keydown, labelled, listing, loaded, opened, phoneApp, ready)
import Backlog.BacklogSection as BacklogSection
import Expect
import Fixtures exposing (emptyBoard)
import Json.Decode as Decode
import Json.Encode as Encode
import Page.Page as Page
import Page.PageKeys as PageKeys
import Set
import State.Snapshot as Snapshot
import State.Snapshot.Backlog as Backlog
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (id, tag)
import TestPage exposing (update, viewing)
import TestQuery exposing (dataPart, dataPiece)
import Threads.Threads as Threads
import Work.WorkSection as WorkSection


suite : Test
suite =
    describe "BacklogSessions"
        [ sessionNames
        , sessionPresses
        , beside
        ]


sessionNames : Test
sessionNames =
    describe "the session named on a line in progress"
        [ describe "which lines name it, and where on the line"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            listing [ row.bead ]
                                |> update (boardRead 1 [ cartDispatch ] row.units)
                                |> viewing
                                |> Query.find [ dataPart row.line ]
                                |> followsTitle row.want
                )
                [ { name = "a bead's row, between its status and its priority", bead = inProgress (item "al-1" 1), units = [ cartUnit "al-1" ], line = "bead", want = [ Progress, SessionButton "Cart dispatch", Priority ] }
                , { name = "an epic's heading, before its priority", bead = inProgress phoneApp, units = [ cartUnit phoneApp.id ], line = "heading", want = [ SessionButton "Cart dispatch", Priority ] }
                , { name = "a ready epic's heading, after \"ready\" and its tags", bead = ready (labelled [ "awaiting-use" ] (inProgress phoneApp)), units = [ cartUnit phoneApp.id ], line = "heading", want = [ Ready, Tag "awaiting-use", SessionButton "Cart dispatch", Priority ] }
                , { name = "a bead's row with no session has nothing about one", bead = inProgress (item "al-1" 1), units = [], line = "bead", want = [ Progress, Priority ] }
                , { name = "an epic's heading with no session has nothing about one", bead = inProgress phoneApp, units = [], line = "heading", want = [ Priority ] }
                , { name = "an open bead names none, though a session records it", bead = item "al-1" 1, units = [ cartUnit "al-1" ], line = "bead", want = [ Status, Priority ] }
                , { name = "an open epic names none, though a session records it", bead = phoneApp, units = [ cartUnit phoneApp.id ], line = "heading", want = [ Priority ] }
                ]
            )
        , test "the name appears, changes and goes as later boards say" <|
            \_ ->
                let
                    reads : Int -> List Snapshot.Running -> Page.Model -> Page.Model
                    reads seq running =
                        update (boardRead seq running [ cartUnit "al-1" ])

                    line : List Follower -> Page.Model -> Expect.Expectation
                    line want =
                        viewing >> Query.find [ dataPart "bead" ] >> followsTitle want
                in
                listing [ inProgress (item "al-1" 1) ]
                    |> reads 1 []
                    |> Expect.all
                        [ line [ Progress, Priority ]
                        , reads 2 [ cartDispatch ] >> line [ Progress, SessionButton "Cart dispatch", Priority ]
                        , reads 2 [ cartDispatch ] >> reads 3 [ { cartDispatch | name = "Mail dispatch" } ] >> line [ Progress, SessionButton "Mail dispatch", Priority ]
                        , reads 2 [ cartDispatch ] >> reads 3 [] >> line [ Progress, Priority ]
                        ]
        ]


sessionPresses : Test
sessionPresses =
    describe "a press on a line's session"
        [ test "sends the project's name and the running session's id, and does not reach the row" <|
            \_ ->
                listing [ inProgress (item "al-1" 1) ]
                    |> update (boardRead 1 [ { cartDispatch | formerly = [ "S0" ] } ] [ Fixtures.unitIn "alpha" "S0" "al-1" ])
                    |> viewing
                    |> Query.find [ tag "button", dataPart "session" ]
                    |> Event.simulate Event.click
                    |> Expect.all
                        [ Event.expect (Page.WorkSessionPressed "alpha" "S1")
                        , Event.expectStopPropagation
                        ]
        , describe "shows the Work tab with the project unfolded, opens no bead and keeps the ticks"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            List.foldl (WorkSection.ProjectToggled >> Page.WorkSectionMsg >> update) (listing [ inProgress (item "al-1" 1) ]) row.folded
                                |> update (Page.BacklogSectionMsg (BacklogSection.BeadTicked { project = "/w/alpha", id = "al-1" }))
                                |> update (Page.WorkSessionPressed "alpha" "S1")
                                |> (\m -> { screen = m.screen, folded = Set.toList m.workSection.foldedProjects, beadOpened = m.modals.bead /= Nothing, ticked = m.backlogSection.ticked })
                                |> Expect.equal { screen = "work", folded = row.stillFolded, beadOpened = False, ticked = [ { project = "/w/alpha", id = "al-1" } ] }
                )
                [ { name = "a folded project is unfolded and another stays folded, though the session has no line there", folded = [ "alpha", "beta" ], stillFolded = [ "beta" ] }
                , { name = "an unfolded project stays unfolded", folded = [ "beta" ], stillFolded = [ "beta" ] }
                ]
            )
        ]


boardRead : Int -> List Snapshot.Running -> List Snapshot.Unit -> Page.Msg
boardRead seq running units =
    TestPage.boardLoaded { emptyBoard | seq = seq, running = running, units = units }


cartDispatch : Snapshot.Running
cartDispatch =
    let
        base : Snapshot.Running
        base =
            Fixtures.running "S1"
    in
    { base | name = "Cart dispatch" }


cartUnit : String -> Snapshot.Unit
cartUnit =
    Fixtures.unitIn "alpha" "S1"


inProgress : Backlog.Item -> Backlog.Item
inProgress bead =
    { bead | status = "in_progress" }


beside : Test
beside =
    describe "the rest of the page"
        [ test "the backlog page draws no asks and no work tree, and keeps the report button" <|
            \_ ->
                loaded
                    |> update (TestPage.boardLoaded busyBoard)
                    |> viewing
                    |> Expect.all
                        [ Query.hasNot [ dataPiece "lanes" ]
                        , Query.hasNot [ id "card-c1" ]
                        , Query.hasNot [ dataPiece "work" ]
                        , Query.has [ id "report-button" ]
                        ]
        , test "the board page draws the asks, no work tree and no backlog" <|
            \_ ->
                opened "board" Nothing
                    |> update (TestPage.boardLoaded busyBoard)
                    |> viewing
                    |> Expect.all
                        [ Query.has [ id "card-c1" ]
                        , Query.hasNot [ dataPiece "work" ]
                        , Query.hasNot [ dataPiece "backlog-project" ]
                        ]
        , test "on the backlog page a card key answers no hidden card" <|
            \_ ->
                loaded
                    |> update (TestPage.boardLoaded busyBoard)
                    |> update (Page.ThreadsMsg (Threads.CardFocused "c1"))
                    |> (\m -> Decode.decodeValue (PageKeys.cardKeyDecoder m) keyA)
                    |> Expect.err
        ]


keyA : Encode.Value
keyA =
    keydown "a"
