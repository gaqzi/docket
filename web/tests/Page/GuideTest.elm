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
import Page.Guide.Samples exposing (sample, shown)
import Page.Guide.SendTest as Send
import Page.Guide.StackTest as Stack
import Page.Guide.StartFormTest as StartForm
import Page.Guide.StartedStackTest as StartedStack
import Page.Guide.TrendsTest as Trends
import Page.Guide.WorkTest as Work
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector exposing (class, exactText, tag)


suite : Test
suite =
    describe "Guide.view"
        [ test "the section headings are Stack, Send, Board and Reporter" <|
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
                        [ ( "Card", holdsSamples Card.captions )
                        , ( "Stack", holdsSamples Stack.captions )
                        , ( "Send", holdsSamples Send.captions )
                        , ( "Board", holdsSamples Board.captions )
                        , ( "Lanes", holdsSamples Board.lanesCaptions )
                        , ( "Masthead", holdsSamples Masthead.captions )
                        , ( "Bar", holdsSamples Bar.captions )
                        , ( "Reporter", holdsSamples Reporter.captions )
                        , ( "Start form", holdsSamples StartForm.captions )
                        , ( "Keycap", holdsSamples Keys.keycapCaptions )
                        , ( "Key list", holdsSamples Keys.captions )
                        , ( "Bead panel", holdsSamples BeadPanel.captions )
                        , ( "Started stack", holdsSamples StartedStack.captions )
                        , ( "Work", holdsSamples Work.captions )
                        , ( "Feed", holdsSamples Feed.captions )
                        , ( "Trends", holdsSamples Trends.captions )
                        , ( "Backlog", holdsSamples Backlog.captions )
                        , ( "Rendered text", holdsSamples RenderedText.captions )
                        , ( "Colours", Query.has [ class "swatch-row" ] )
                        , ( "Connection line", holdsSamples ConnectionLine.captions )
                        ]
        ]


{-| The guide's children after its title: for each section its heading, then
the block under it, with the check of what that block holds.
-}
sectionsAre : List ( String, Query.Single () -> Expect.Expectation ) -> Query.Multiple () -> Expect.Expectation
sectionsAre sections =
    Expect.all
        (Query.count (Expect.equal (1 + 2 * List.length sections))
            :: List.concat
                (List.indexedMap
                    (\index ( heading, holds ) ->
                        [ Query.index (1 + 2 * index) >> Query.has [ tag "h3", exactText heading ]
                        , Query.index (2 + 2 * index) >> holds
                        ]
                    )
                    sections
                )
        )


{-| A figure for each of these samples, in this order, and no other.
-}
holdsSamples : List String -> Query.Single () -> Expect.Expectation
holdsSamples captions =
    Query.findAll [ tag "figure" ]
        >> Expect.all
            (Query.count (Expect.equal (List.length captions))
                :: List.indexedMap sample captions
            )
