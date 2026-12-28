module Page.MainTest exposing (suite)

import Expect
import Fixtures exposing (card, emptyBoard)
import Html.Attributes
import Main
import Page.Page as Page
import Page.PageView as PageView
import Reports.Reporter as Reporter
import State.Changes.UnsentReports as UnsentReports
import State.Snapshot as Snapshot exposing (Status(..))
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, exactText, id, tag, text)
import TestPage exposing (apply, flags, update, viewing)
import TestQuery exposing (dataPart, dataPiece, dataState)
import Threads.Threads as Threads
import Threads.ThreadsFixtures exposing (keycapOf, session, sessionIn, unit, viewAfter, viewingSessions)


suite : Test
suite =
    describe "Main"
        [ test "the style-guide view draws the guide, only the report buttons of its Bar and Reporter samples, and its board sample and the lanes sample's two boards hold their project headings" <|
            \_ ->
                Main.init { flags | view = "style-guide" }
                    |> Tuple.first
                    |> viewing
                    |> Expect.all
                        [ Query.has [ class "guide" ]
                        , Query.findAll [ id "report-button" ] >> Query.count (Expect.equal 2)
                        , Query.find [ tag "figure", attribute (Html.Attributes.attribute "data-sample" "default") ]
                            >> Query.findAll [ attribute (Html.Attributes.attribute "data-piece" "board") ]
                            >> Expect.all
                                [ Query.count (Expect.equal 1)
                                , Query.index 0 >> Query.findAll [ tag "h2" ] >> Query.count (Expect.equal 1)
                                , Query.index 0 >> Query.find [ tag "h2" ] >> Query.has [ exactText "docket" ]
                                ]
                        , Query.find [ tag "figure", attribute (Html.Attributes.attribute "data-sample" "two projects") ]
                            >> Query.findAll [ attribute (Html.Attributes.attribute "data-piece" "board") ]
                            >> Expect.all
                                [ Query.count (Expect.equal 2)
                                , Query.index 0 >> Query.findAll [ tag "h2" ] >> Query.count (Expect.equal 1)
                                , Query.index 0 >> Query.find [ tag "h2" ] >> Query.has [ exactText "docket" ]
                                , Query.index 1 >> Query.findAll [ tag "h2" ] >> Query.count (Expect.equal 1)
                                , Query.index 1 >> Query.find [ tag "h2" ] >> Query.has [ exactText "shop" ]
                                ]
                        ]
        , test "the board screen's document title is the title made from its board" <|
            \_ ->
                update (TestPage.boardLoaded { emptyBoard | sessions = [ session [ card, { card | id = "c2" } ] ] }) (Main.init { flags | view = "board" } |> Tuple.first)
                    |> PageView.document
                    |> .title
                    |> Expect.equal "(2) docket"
        , test "the style-guide screen's document title is docket whatever the board holds" <|
            \_ ->
                Main.init { flags | view = "style-guide" }
                    |> Tuple.first
                    |> (\m -> { m | board = { emptyBoard | sessions = [ session [ card ] ] } })
                    |> PageView.document
                    |> .title
                    |> Expect.equal "docket"
        , test "the board view draws no style-guide figure" <|
            \_ ->
                viewingSessions [ session [ card ] ]
                    |> Expect.all
                        [ Query.findAll [ tag "figure" ] >> Query.count (Expect.equal 0)
                        , Query.has [ id "report-button" ]
                        ]
        , test "the report button is the reporter piece" <|
            \_ ->
                viewingSessions [ session [ card ] ]
                    |> Query.find [ id "report-button" ]
                    |> Query.has [ dataPiece "report-button" ]
        , test "on the mockup board the Report button reads Report, then the ~ keycap of class k" <|
            \_ ->
                viewing (summaryLoaded mockupSessions)
                    |> Query.find [ id "report-button" ]
                    |> Query.children []
                    |> Expect.all
                        [ Query.count (Expect.equal 2)
                        , Query.index 0 >> Query.has [ text "Report" ]
                        , Query.index 1 >> Query.has [ keycapOf "~", class "k" ]
                        ]
        , test "the report box is the reporter piece, empty then with text" <|
            \_ ->
                Expect.all
                    [ \_ -> reporterView identity |> Query.find [ id "report-box" ] |> Query.has [ dataPiece "report-box", dataState "empty" ]
                    , \_ -> reporterViewAfter [ Page.ReporterMsg (Reporter.ReportTyped "it broke") ] |> Query.find [ id "report-box" ] |> Query.has [ dataPiece "report-box", dataState "with text" ]
                    , \_ ->
                        reporterView identity
                            |> Expect.all
                                [ Query.has [ id "report-text" ]
                                , Query.has [ id "report-files" ]
                                , Query.has [ id "report-send" ]
                                , Query.has [ id "report-cancel" ]
                                ]
                    ]
                    ()
        , test "the notice is the notice piece" <|
            \_ ->
                viewAfter [ Page.ReporterMsg Reporter.ReportOpened, Page.ReporterMsg (Reporter.ReportTyped "it broke"), Page.ReporterMsg (Reporter.ReportScrolled { x = 0, y = 0 }), Page.ReporterMsg (Reporter.ReportReplied "page-1:1" (UnsentReports.Filed "r1")) ]
                    |> Query.find [ id "report-notice" ]
                    |> Expect.all
                        [ Query.has [ dataPiece "notice" ]
                        , Query.has [ exactText "Filed r1" ]
                        ]
        , describe "the summary line"
            [ test "the page shows the heading Docket and counts the mockup board's cards over both stacks" <|
                \_ ->
                    viewing (summaryLoaded mockupSessions)
                        |> Expect.all
                            [ Query.findAll [ tag "h1" ] >> Query.count (Expect.equal 1)
                            , Query.find [ dataPiece "bar" ] >> Query.find [ tag "h1" ] >> Query.has [ exactText "Docket" ]
                            , summaryReads "2 stacks: 2 open, 2 answered, 1 parked"
                            ]
            , test "one stack is counted in the singular" <|
                \_ ->
                    viewing (summaryLoaded [ sessionIn "invoice-flow" "/home/ba/workspace/shop" [ { card | id = "c1", source = "shop-42" } ] ])
                        |> summaryReads "1 stack: 1 open, 0 answered, 0 parked"
            , test "an empty board still shows the summary" <|
                \_ ->
                    viewing (summaryLoaded [])
                        |> summaryReads "0 stacks: 0 open, 0 answered, 0 parked"
            , test "a sent card leaves the count once the board reloads with the changes" <|
                \_ ->
                    summaryLoaded mockupSessions
                        |> apply
                            [ Page.ThreadsMsg (Threads.SendPressed "orm-post")
                            , TestPage.replyLanded "page-1:1" 2
                            , TestPage.boardChanged
                                { emptyBoard
                                    | seq = 2
                                    , prefixes = [ "shop" ]
                                    , sessions = [ sessionIn "orm-post" "/home/ba/workspace/blog" [ { ormTyped | status = Sent } ] ]
                                }
                            ]
                        |> viewing
                        |> summaryReads "2 stacks: 2 open, 1 answered, 1 parked"
            , test "a pick still on its way to docket is counted as answered" <|
                \_ ->
                    summaryLoaded mockupSessions
                        |> apply [ Page.ThreadsMsg (Threads.AnswerPressed "c2" "8080") ]
                        |> viewing
                        |> summaryReads "2 stacks: 1 open, 3 answered, 1 parked"
            , describe "it counts only the cards the stacks show"
                (List.map
                    (\( name, sessions ) ->
                        test name <|
                            \_ ->
                                viewing (summaryLoaded sessions)
                                    |> summaryReads "1 stack: 1 open, 0 answered, 0 parked"
                    )
                    [ ( "sent and withdrawn cards in a shown stack count nowhere"
                      , [ session [ card, { card | id = "c2", status = Sent }, { card | id = "c3", status = Withdrawn } ] ]
                      )
                    , ( "a stack whose cards are all sent or withdrawn is not counted"
                      , [ session [ card ]
                        , sessionIn "s2" "/work/p" [ { card | id = "c2", status = Sent }, { card | id = "c3", status = Withdrawn } ]
                        ]
                      )
                    ]
                )
            , test "the bar comes before the summary, which sits right above the lanes, with no Work section between them" <|
                \_ ->
                    update (TestPage.boardLoaded { emptyBoard | units = [ unit ], sessions = [ session [ card ] ] }) TestPage.fresh
                        |> viewing
                        |> Query.children []
                        |> Expect.all
                            [ Query.index -3 >> Query.has [ dataPiece "bar" ]
                            , Query.index -2 >> Query.has [ dataPiece "masthead" ]
                            , Query.index -1 >> Query.has [ dataPiece "lanes" ]
                            ]
            , test "while a report restores the bar's heading stays and no summary is shown" <|
                \_ ->
                    Main.init { flags | report = Just "r1" }
                        |> Tuple.first
                        |> viewing
                        |> Expect.all
                            [ Query.find [ dataPiece "bar" ] >> Query.find [ tag "h1" ] >> Query.has [ exactText "Docket" ]
                            , Query.findAll [ dataPart "summary" ] >> Query.count (Expect.equal 0)
                            ]
            ]
        ]


summaryLoaded : List Snapshot.Session -> Page.Model
summaryLoaded sessions =
    update (TestPage.boardLoaded { emptyBoard | prefixes = [ "shop" ], sessions = sessions }) TestPage.fresh


summaryReads : String -> Query.Single Page.Msg -> Expect.Expectation
summaryReads line view =
    view
        |> Query.find [ dataPiece "masthead" ]
        |> Query.find [ dataPart "summary" ]
        |> Query.has [ exactText line ]


{-| The epic's mockup snapshot: two stacks, five cards.
-}
mockupSessions : List Snapshot.Session
mockupSessions =
    [ sessionIn "invoice-flow"
        "/home/ba/workspace/shop"
        [ { card | id = "c1", source = "shop-42", options = [ "Round each line", "Round the total" ], status = Answered, answer = "Round each line" }
        , { card | id = "c2", source = "shop-42" }
        , { card | id = "c3", source = "shop-42" }
        ]
    , sessionIn "orm-post"
        "/home/ba/workspace/blog"
        [ ormTyped
        , { card
            | id = "c5"
            , source = "Draft: Why I stopped using an ORM"
            , question = "Include the benchmark chart, or link to the gist?"
            , options = [ "chart", "gist" ]
            , recommendation = "chart"
            , status = Later
          }
        ]
    ]


ormTyped : Snapshot.Card
ormTyped =
    { card | id = "c4", source = "Draft: Why I stopped using an ORM", status = Answered, answer = "Five years of hand-written SQL" }


reporterView : (Page.Model -> Page.Model) -> Query.Single Page.Msg
reporterView change =
    update (Page.ReporterMsg Reporter.ReportOpened) TestPage.fresh
        |> change
        |> viewing


reporterViewAfter : List Page.Msg -> Query.Single Page.Msg
reporterViewAfter msgs =
    reporterView (\m -> apply msgs m)
