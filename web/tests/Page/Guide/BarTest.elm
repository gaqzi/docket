module Page.Guide.BarTest exposing (captions, suite)

import Expect
import Html.Attributes
import Json.Encode as Encode
import Page.Guide.Samples exposing (byCaption, linesRead, shown)
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, exactText, tag)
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
        , describe "a press in the bar, no counts sample sends the guide's one message, which changes nothing"
            (List.map
                (\( name, control, press ) ->
                    test name <|
                        \_ ->
                            shown
                                |> byCaption "bar, no counts"
                                |> Query.find [ control ]
                                |> Event.simulate press
                                |> Event.expect ()
                )
                [ ( "on Threads", attribute (Html.Attributes.href "/"), plainPress )
                , ( "on Work", attribute (Html.Attributes.href "/work"), plainPress )
                , ( "on Backlog", attribute (Html.Attributes.href "/backlog"), plainPress )
                , ( "on Feed", attribute (Html.Attributes.href "/feed"), plainPress )
                , ( "on Start a session", dataPiece "start-button", Event.click )
                , ( "on Report", dataPiece "report-button", Event.click )
                , ( "on Reports", dataPiece "reports-button", Event.click )
                ]
            )
        ]


{-| A click the page takes itself: the main button with no modifier held.
-}
plainPress : ( String, Encode.Value )
plainPress =
    Event.custom "click"
        (Encode.object
            (( "button", Encode.int 0 )
                :: List.map (\key -> ( key, Encode.bool False )) [ "ctrlKey", "metaKey", "shiftKey", "altKey" ]
            )
        )
