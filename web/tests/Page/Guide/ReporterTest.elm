module Page.Guide.ReporterTest exposing (captions, suite)

import Expect
import Html.Attributes
import Page.Guide.Samples exposing (byCaption, disabledAttribute, linesRead, shown)
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, exactText, tag, text)
import TestQuery exposing (dataPart, dataPiece, dataState)


{-| The section's samples, in the order the guide draws them.
-}
captions : List String
captions =
    [ "Report button"
    , "keys hint"
    , "empty"
    , "with text"
    , "not filed"
    , "Filed r1"
    , "newer version"
    , "with files"
    , "not filed, box with text"
    , "reports list"
    , "reports list, empty"
    ]


suite : Test
suite =
    describe "Guide.view"
        [ test "the report button sample is the report-button piece in the default state" <|
            \_ ->
                shown
                    |> byCaption "Report button"
                    |> Query.find [ dataPiece "report-button" ]
                    |> Expect.all
                        [ Query.has [ dataState "default" ]
                        , Query.has [ tag "button" ]
                        , Query.has [ exactText "Report" ]
                        ]
        , test "the report box samples are report boxes in the state their caption names" <|
            \_ ->
                shown
                    |> Expect.all
                        [ byCaption "empty" >> Query.find [ dataPiece "report-box" ] >> Query.has [ dataState "empty" ]
                        , byCaption "with text" >> Query.find [ dataPiece "report-box" ] >> Query.has [ dataState "with text" ]
                        , byCaption "not filed" >> Query.find [ dataPiece "report-box" ] >> Query.has [ dataPiece "unsent-reports" ]
                        ]
        , test "the empty sample has no text, the with text sample holds the sample text" <|
            \_ ->
                shown
                    |> Expect.all
                        [ byCaption "empty" >> Query.find [ dataPart "text" ] >> Query.has [ attribute (Html.Attributes.value "") ]
                        , byCaption "with text" >> Query.find [ dataPart "text" ] >> Query.has [ attribute (Html.Attributes.value "The Send button is hidden") ]
                        ]
        , test "the not filed sample lists unsent reports, one waiting and one refused, and the empty and with text samples none" <|
            \_ ->
                shown
                    |> Expect.all
                        [ byCaption "empty" >> Query.hasNot [ dataPiece "unsent-reports" ]
                        , byCaption "with text" >> Query.hasNot [ dataPiece "unsent-reports" ]
                        , byCaption "not filed" >> Query.findAll [ dataPart "report" ] >> Query.count (Expect.equal 2)
                        , byCaption "not filed" >> Query.findAll [ dataPart "report" ] >> Query.index 0 >> Query.find [ dataPart "state" ] >> Query.has [ exactText "Waiting for a connection" ]
                        , byCaption "not filed" >> Query.findAll [ dataPart "report" ] >> Query.index 1 >> Query.find [ dataPart "state" ] >> Query.has [ text "Not filed: " ]
                        , byCaption "not filed" >> Query.findAll [ dataPart "report" ] >> Query.index 1 >> Query.has [ dataPart "put-back" ]
                        , byCaption "not filed" >> Query.findAll [ dataPart "report" ] >> Query.index 1 >> Query.has [ dataPart "discard" ]
                        ]
        , test "each report box sample holds the file input, File and Cancel" <|
            \_ ->
                shown
                    |> Expect.all
                        (List.concatMap
                            (\name ->
                                [ byCaption name >> Query.find [ dataPart "files" ] >> Query.has [ tag "input" ]
                                , byCaption name >> Query.find [ dataPart "file" ] >> Query.has [ exactText "File" ]
                                , byCaption name >> Query.find [ dataPart "cancel" ] >> Query.has [ exactText "Cancel" ]
                                ]
                            )
                            [ "empty", "with text", "not filed" ]
                        )
        , test "the notice sample is the notice piece holding Filed r1" <|
            \_ ->
                shown
                    |> byCaption "Filed r1"
                    |> Query.find [ dataPiece "notice" ]
                    |> Expect.all
                        [ Query.has [ dataState "default" ]
                        , Query.has [ exactText "Filed r1" ]
                        ]
        , test "the newer version sample is the reload piece in the default state" <|
            \_ ->
                shown
                    |> byCaption "newer version"
                    |> Query.find [ dataPiece "reload" ]
                    |> Expect.all
                        [ Query.has [ dataState "default" ]
                        , Query.has [ exactText "A newer version is ready. " ]
                        , Query.find [ tag "button" ] >> Query.has [ exactText "Reload" ]
                        , Query.has [ exactText " (text you have typed but not sent is lost)" ]
                        ]
        , test "the reporter samples are drawn in a guide-flow wrapper" <|
            \_ ->
                shown
                    |> Expect.all
                        (List.map
                            (\( caption, name ) -> byCaption caption >> Query.find [ class "guide-flow" ] >> Query.has [ dataPiece name ])
                            [ ( "Report button", "report-button" ), ( "empty", "report-box" ), ( "with text", "report-box" ), ( "not filed", "report-box" ), ( "Filed r1", "notice" ), ( "newer version", "reload" ) ]
                        )
        , test "the keys hint sample is the keys hint piece, drawn in a guide-flow wrapper" <|
            \_ ->
                shown
                    |> byCaption "keys hint"
                    |> Query.find [ class "guide-flow" ]
                    |> Query.has [ dataPart "keys-hint" ]
        , test "the Reporter section holds its eleven samples, and the Start form section follows it" <|
            \_ ->
                shown
                    |> Query.children []
                    |> Expect.all
                        [ Query.index 16 >> Query.findAll [ tag "figure" ] >> Query.count (Expect.equal 11)
                        , Query.index 17 >> Query.has [ tag "h3", exactText "Start form" ]
                        ]
        , test "the with files sample is a report box in the flow that names its two chosen files" <|
            \_ ->
                shown
                    |> byCaption "with files"
                    |> Query.find [ class "guide-flow" ]
                    |> Query.find [ dataPiece "report-box" ]
                    |> Query.children []
                    |> Query.index 2
                    |> Query.children []
                    |> linesRead [ "screen.png", "server.log" ]
        , test "the not filed, box with text sample is a report box with text over a refused report whose Put back is disabled" <|
            \_ ->
                shown
                    |> byCaption "not filed, box with text"
                    |> Query.find [ class "guide-flow" ]
                    |> Query.find [ dataPiece "report-box" ]
                    |> Expect.all
                        [ Query.has [ dataState "with text" ]
                        , Query.find [ tag "textarea" ] >> Query.has [ attribute (Html.Attributes.value "The Send button is hidden") ]
                        , Query.find [ dataPiece "unsent-reports" ]
                            >> Query.findAll [ dataPart "report" ]
                            >> Expect.all
                                [ Query.count (Expect.equal 1)
                                , Query.index 0 >> Query.find [ dataPart "text" ] >> Query.has [ exactText "The count is off" ]
                                , Query.index 0 >> Query.find [ dataPart "state" ] >> Query.has [ exactText "Not filed: docket is stopping" ]
                                , Query.index 0 >> Query.find [ dataPart "put-back" ] >> Query.has [ exactText "Put back", disabledAttribute ]
                                , Query.index 0 >> Query.find [ dataPart "discard" ] >> Query.has [ exactText "Discard" ]
                                ]
                        ]
        , test "the reports list sample is the list in the flow, three reports not handled yet over one in a bead" <|
            \_ ->
                shown
                    |> byCaption "reports list"
                    |> Query.find [ class "guide-flow" ]
                    |> Query.find [ dataPiece "reports-list" ]
                    |> Expect.all
                        [ Query.findAll [ dataPart "group" ] >> Query.count (Expect.equal 2)
                        , Query.find [ dataPart "group", dataState "unhandled" ]
                            >> Expect.all
                                [ Query.find [ dataPart "heading" ] >> Query.has [ exactText "Not handled yet (3)" ]
                                , Query.findAll [ dataPart "report" ]
                                    >> Expect.all
                                        [ Query.count (Expect.equal 3)
                                        , Query.index 0 >> Query.find [ dataPart "text" ] >> Query.has [ exactText "The Send button is hidden" ]
                                        , Query.index 1 >> Query.find [ dataPart "files" ] >> Query.has [ exactText "screen.png, server.log" ]
                                        , Query.index 1 >> Query.hasNot [ dataPart "text" ]
                                        , Query.index 2 >> Query.find [ dataPart "lost" ] >> Query.has [ exactText "its text is no longer in docket's log files" ]
                                        ]
                                , Query.hasNot [ dataPart "bead" ]
                                ]
                        , Query.find [ dataPart "group", dataState "in-bead" ]
                            >> Expect.all
                                [ Query.find [ dataPart "heading" ] >> Query.has [ exactText "In a bead (1)" ]
                                , Query.findAll [ dataPart "report" ] >> Query.count (Expect.equal 1)
                                , Query.find [ dataPart "bead" ] >> Query.find [ dataPart "bead-link" ] >> Query.has [ exactText "dk-12" ]
                                , Query.find [ dataPart "title" ] >> Query.has [ exactText "Show the cart total" ]
                                , Query.find [ dataPart "status" ] >> Query.has [ exactText "open" ]
                                ]
                        ]
        , test "the reports list, empty sample is the list in the flow saying there are no open reports" <|
            \_ ->
                shown
                    |> byCaption "reports list, empty"
                    |> Query.find [ class "guide-flow" ]
                    |> Query.find [ dataPiece "reports-list" ]
                    |> Expect.all
                        [ Query.has [ exactText "No open reports" ]
                        , Query.hasNot [ dataPart "group" ]
                        , Query.find [ dataPart "close" ] >> Query.has [ exactText "Close" ]
                        ]
        , describe "what a new reporter sample can send is the guide's one message, which changes nothing"
            (List.map
                (\( name, ( caption, part ), sent ) ->
                    test name <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> Query.find [ dataPart part ]
                                |> Event.simulate sent
                                |> Event.expect ()
                )
                [ ( "typing in the box with files", ( "with files", "text" ), Event.input "more" )
                , ( "File on the box with files", ( "with files", "file" ), Event.click )
                , ( "Cancel on the box with files", ( "with files", "cancel" ), Event.click )
                , ( "Discard on the refused report", ( "not filed, box with text", "discard" ), Event.click )
                , ( "Close on the reports list", ( "reports list", "close" ), Event.click )
                , ( "the bead link on the reports list", ( "reports list", "bead-link" ), Event.click )
                , ( "Close on the empty reports list", ( "reports list, empty", "close" ), Event.click )
                ]
            )
        ]
