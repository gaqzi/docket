module Page.GuideTest exposing (suite)

import Expect
import Page.Guide.BacklogTest as Backlog
import Page.Guide.BarTest as Bar
import Page.Guide.BeadPanelTest as BeadPanel
import Page.Guide.BoardTest as Board
import Page.Guide.CardTest as Card
import Page.Guide.ConnectionLineTest as ConnectionLine
import Page.Guide.FeedTest as Feed
import Page.Guide.KeysTest as Keys
import Page.Guide.MastheadTest as Masthead
import Page.Guide.RenderedTextTest as RenderedText
import Page.Guide.ReporterTest as Reporter
import Page.Guide.Samples exposing (sample, sampleNamed, shown)
import Page.Guide.SendTest as Send
import Page.Guide.StackTest as Stack
import Page.Guide.StartFormTest as StartForm
import Page.Guide.StartedStackTest as StartedStack
import Page.Guide.WorkTest as Work
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector exposing (class, exactText, tag)


suite : Test
suite =
    describe "Guide.view"
        [ test "the samples are drawn in order, each in a figure named for its caption" <|
            \_ ->
                shown
                    |> Query.findAll [ tag "figure" ]
                    |> Expect.all
                        (Query.count (Expect.atLeast 32)
                            :: List.indexedMap sample
                                (List.concat
                                    [ Card.captions
                                    , Stack.captions
                                    , Send.captions
                                    , Board.captions
                                    , Masthead.captions
                                    , Bar.captions
                                    , Reporter.captions
                                    , StartForm.captions
                                    , Keys.captions
                                    , BeadPanel.captions
                                    , StartedStack.captions
                                    , Work.captions
                                    , Feed.captions
                                    , Backlog.captions
                                    , RenderedText.captions
                                    , ConnectionLine.captions
                                    ]
                                )
                        )
        , test "the section headings are Stack, Send, Board and Reporter" <|
            \_ ->
                shown
                    |> Query.findAll [ tag "h3" ]
                    |> Expect.all
                        [ Query.keep (exactText "Stack") >> Query.count (Expect.equal 1)
                        , Query.keep (exactText "Send") >> Query.count (Expect.equal 1)
                        , Query.keep (exactText "Board") >> Query.count (Expect.equal 1)
                        , Query.keep (exactText "Reporter") >> Query.count (Expect.equal 1)
                        ]
        , test "each section is its heading, then the block that holds its samples, in this order" <|
            \_ ->
                shown
                    |> Query.children []
                    |> sectionsAre
                        [ ( "Card", sampleNamed "open" )
                        , ( "Stack", sampleNamed "inactive" )
                        , ( "Send", sampleNamed "with answers" )
                        , ( "Board", sampleNamed "default" )
                        , ( "Lanes", sampleNamed "two projects" )
                        , ( "Masthead", sampleNamed "masthead" )
                        , ( "Bar", sampleNamed "bar" )
                        , ( "Reporter", sampleNamed "Report button" )
                        , ( "Start form", sampleNamed "start button, not sent yet" )
                        , ( "Keycap", sampleNamed "keycap" )
                        , ( "Key list", sampleNamed "key list" )
                        , ( "Bead panel", sampleNamed "bead shown" )
                        , ( "Started stack", sampleNamed "started, short prompt" )
                        , ( "Work", sampleNamed "tree" )
                        , ( "Feed", sampleNamed "feed" )
                        , ( "Backlog", sampleNamed "scheduler, not sent yet" )
                        , ( "Rendered text", sampleNamed "markdown" )
                        , ( "Colours", class "swatch-row" )
                        , ( "Connection line", sampleNamed "no connection" )
                        ]
        ]


{-| The guide's children after its title: for each section its heading, then
the block under it, known by something it holds.
-}
sectionsAre : List ( String, Test.Html.Selector.Selector ) -> Query.Multiple msg -> Expect.Expectation
sectionsAre sections =
    Expect.all
        (Query.count (Expect.equal (1 + 2 * List.length sections))
            :: List.concat
                (List.indexedMap
                    (\index ( heading, held ) ->
                        [ Query.index (1 + 2 * index) >> Query.has [ tag "h3", exactText heading ]
                        , Query.index (2 + 2 * index) >> Query.has [ held ]
                        ]
                    )
                    sections
                )
        )
