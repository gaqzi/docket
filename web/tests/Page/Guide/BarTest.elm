module Page.Guide.BarTest exposing (captions, suite)

import Expect
import Page.Guide.Samples exposing (byCaption, linesRead, shown)
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector exposing (class, exactText, tag)
import TestQuery exposing (dataPart, dataPiece)


{-| The section's samples, in the order the guide draws them.
-}
captions : List String
captions =
    [ "bar"
    , "bar, no counts"
    ]


suite : Test
suite =
    describe "Guide.view"
        [ test "the bar sample is the bar piece holding the heading, the tabs, the keys hint and the Report button" <|
            \_ ->
                shown
                    |> byCaption "bar"
                    |> Query.find [ dataPiece "bar" ]
                    |> Expect.all
                        [ Query.find [ tag "h1" ] >> Query.has [ exactText "Docket" ]
                        , Query.has [ dataPiece "tabs" ]
                        , Query.has [ dataPart "keys-hint" ]
                        , Query.has [ dataPiece "report-button" ]
                        ]
        , test "the Bar section holds its two samples, and the Reporter section follows it" <|
            \_ ->
                shown
                    |> Query.children []
                    |> Expect.all
                        [ Query.index 14 >> Query.findAll [ tag "figure" ] >> Query.count (Expect.equal 2)
                        , Query.index 15 >> Query.has [ tag "h3", exactText "Reporter" ]
                        ]
        , test "the bar, no counts sample is the whole bar in the flow, its sections and Reports named with no number" <|
            \_ ->
                shown
                    |> byCaption "bar, no counts"
                    |> Query.find [ class "guide-flow" ]
                    |> Query.find [ dataPiece "bar" ]
                    |> Expect.all
                        [ Query.find [ tag "h1" ] >> Query.has [ exactText "Docket" ]
                        , Query.find [ dataPiece "tabs" ]
                            >> Query.findAll [ tag "a" ]
                            >> linesRead [ "Threads", "Work", "Backlog", "Feed" ]
                        , Query.has [ dataPart "keys-hint" ]
                        , Query.find [ dataPiece "start-button" ] >> Query.has [ exactText "Start a session" ]
                        , Query.find [ dataPiece "start-button" ] >> Query.hasNot [ dataPart "unsent" ]
                        , Query.has [ dataPiece "report-button" ]
                        , Query.find [ dataPiece "reports-button" ] >> Query.has [ exactText "Reports" ]
                        ]
        ]
