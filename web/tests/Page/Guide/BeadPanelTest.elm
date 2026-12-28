module Page.Guide.BeadPanelTest exposing (captions, suite)

import Expect
import Html.Attributes
import Page.Guide.Samples exposing (byCaption, sampleNamed, shown)
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, exactText, tag, text)
import TestQuery exposing (dataPart, dataPiece, dataState)


{-| The section's samples, in the order the guide draws them.
-}
captions : List String
captions =
    [ "bead shown"
    , "bead error"
    , "bead title"
    , "bead title error"
    , "file shown"
    , "file error"
    , "scheduler off"
    , "scheduler on"
    , "file image"
    , "file coloured"
    , "withdrawn while typing"
    , "sent while typing"
    , "bead loading"
    , "file loading"
    , "bead, every text"
    ]


suite : Test
suite =
    describe "Guide.view"
        [ test "the bead shown sample has labels" <|
            \_ ->
                shown
                    |> Query.find [ tag "figure", attribute (Html.Attributes.attribute "data-sample" "bead shown") ]
                    |> Query.findAll [ dataPart "label" ]
                    |> Query.count (Expect.atLeast 1)
        , test "the bead panel samples are bead-panel pieces in the shown and error states" <|
            \_ ->
                shown
                    |> Expect.all
                        [ byCaption "bead shown" >> Query.find [ dataPiece "bead-panel" ] >> Query.has [ dataState "shown" ]
                        , byCaption "bead error" >> Query.find [ dataPiece "bead-panel" ] >> Query.has [ dataState "error" ]
                        ]
        , test "the shown bead sample holds a title, a status and a description" <|
            \_ ->
                shown
                    |> byCaption "bead shown"
                    |> Expect.all
                        [ Query.has [ dataPart "id" ]
                        , Query.has [ dataPart "title" ]
                        , Query.has [ dataPart "status" ]
                        , Query.has [ dataPart "description" ]
                        , Query.has [ dataPart "close" ]
                        ]
        , test "the error bead sample holds the sample error and no bead fields" <|
            \_ ->
                shown
                    |> byCaption "bead error"
                    |> Expect.all
                        [ Query.find [ dataPart "error" ] >> Query.has [ exactText "sh-99 was not found in /work/shop" ]
                        , Query.hasNot [ dataPart "title" ]
                        , Query.has [ dataPart "close" ]
                        ]
        , test "the bead title samples are bead-title pieces in the title and error states, holding only the text" <|
            \_ ->
                shown
                    |> Expect.all
                        [ byCaption "bead title" >> Query.find [ dataPiece "bead-title" ] >> Query.has [ dataState "title", exactText "Ship the cart" ]
                        , byCaption "bead title error" >> Query.find [ dataPiece "bead-title" ] >> Query.has [ dataState "error", exactText "sh-99 was not found in /work/shop" ]
                        ]
        , test "the bead title samples are drawn in the page's flow, not placed at an anchor" <|
            \_ ->
                shown
                    |> Expect.all
                        [ byCaption "bead title" >> Query.hasNot [ class "bead-title-place" ]
                        , byCaption "bead title error" >> Query.hasNot [ class "bead-title-place" ]
                        ]
        , test "the file panel samples are file-panel pieces, one shown as text and one as an error" <|
            \_ ->
                shown
                    |> Expect.all
                        [ Query.find [ sampleNamed "file shown" ] >> Query.find [ dataPiece "file-panel" ] >> Query.has [ dataState "shown" ]
                        , Query.find [ sampleNamed "file error" ] >> Query.find [ dataPiece "file-panel" ] >> Query.has [ dataState "error" ]
                        ]
        , test "the shown file sample holds a path, its text and a close button" <|
            \_ ->
                shown
                    |> Query.find [ sampleNamed "file shown" ]
                    |> Expect.all
                        [ Query.has [ dataPart "path" ]
                        , Query.find [ dataPart "text" ] >> Query.has [ attribute (Html.Attributes.style "white-space" "pre-wrap") ]
                        , Query.has [ dataPart "close" ]
                        ]
        , test "the shown file sample marks one line, the third, and shows its text" <|
            \_ ->
                shown
                    |> Query.find [ sampleNamed "file shown" ]
                    |> Query.findAll [ attribute (Html.Attributes.attribute "data-marked" "true") ]
                    |> Expect.all
                        [ Query.count (Expect.equal 1)
                        , Query.index 0 >> Query.has [ attribute (Html.Attributes.attribute "data-line" "3"), exactText "// Carts are kept a day.\n" ]
                        ]
        , test "the shown file sample is a plain file's, named notes.txt" <|
            \_ ->
                shown
                    |> Query.find [ sampleNamed "file shown" ]
                    |> Expect.all
                        [ Query.find [ dataPart "path" ] >> Query.has [ text "notes.txt" ]
                        , Query.find [ dataPart "text" ] >> Query.hasNot [ class "file-text-coloured" ]
                        ]
        , test "the coloured file sample is a shown file-panel piece, coloured, with one line marked" <|
            \_ ->
                shown
                    |> Query.find [ sampleNamed "file coloured" ]
                    |> Expect.all
                        [ Query.find [ dataPiece "file-panel" ] >> Query.has [ dataState "shown" ]
                        , Query.find [ dataPart "text" ] >> Query.has [ class "file-text-coloured" ]
                        , Query.findAll [ attribute (Html.Attributes.attribute "data-marked" "true") ] >> Query.count (Expect.equal 1)
                        ]
        , test "the image file sample is a shown file-panel piece holding an image" <|
            \_ ->
                shown
                    |> Query.find [ sampleNamed "file image" ]
                    |> Expect.all
                        [ Query.find [ dataPiece "file-panel" ] >> Query.has [ dataState "shown" ]
                        , Query.find [ dataPart "image" ] >> Query.has [ tag "img" ]
                        , Query.has [ dataPart "path" ]
                        , Query.hasNot [ dataPart "text" ]
                        , Query.has [ dataPart "close" ]
                        ]
        , test "the error file sample holds an error text and no file text" <|
            \_ ->
                shown
                    |> Query.find [ sampleNamed "file error" ]
                    |> Expect.all
                        [ Query.has [ dataPart "path" ]
                        , Query.has [ dataPart "error" ]
                        , Query.hasNot [ dataPart "text" ]
                        , Query.has [ dataPart "close" ]
                        ]
        , describe "the scheduler samples are scheduler pieces, off and on"
            (List.map
                (\( name, says, press ) ->
                    test name <|
                        \_ ->
                            shown
                                |> Query.find [ sampleNamed name ]
                                |> Query.find [ dataPiece "scheduler" ]
                                |> Expect.all
                                    [ Query.find [ dataPart "state" ] >> Query.has [ exactText says ]
                                    , Query.find [ tag "button" ] >> Query.has [ exactText press ]
                                    ]
                )
                [ ( "scheduler off", "Scheduler off", "Start the scheduler" )
                , ( "scheduler on", "Scheduler on", "Stop the scheduler" )
                ]
            )
        , test "the Bead panel section holds its fifteen samples, and the Started stack section follows it" <|
            \_ ->
                shown
                    |> Query.children []
                    |> Expect.all
                        [ Query.index 24 >> Query.findAll [ tag "figure" ] >> Query.count (Expect.equal 15)
                        , Query.index 25 >> Query.has [ tag "h3", exactText "Started stack" ]
                        ]
        , describe "a loading sample is a panel in the flow holding what was asked for and Close, nothing else"
            (List.map
                (\( caption, ( piece, part ), asked ) ->
                    test caption <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> Query.find [ class "guide-flow" ]
                                |> Query.find [ dataPiece piece ]
                                |> Expect.all
                                    [ Query.has [ dataState "loading" ]
                                    , Query.children [] >> Query.count (Expect.equal 1)
                                    , Query.children []
                                        >> Query.index 0
                                        >> Query.children []
                                        >> Expect.all
                                            [ Query.count (Expect.equal 2)
                                            , Query.index 0 >> Query.has [ dataPart part, exactText asked ]
                                            , Query.index 1 >> Query.has [ dataPart "close", exactText "Close" ]
                                            ]
                                    ]
                )
                [ ( "bead loading", ( "bead-panel", "id" ), "sh-12" )
                , ( "file loading", ( "file-panel", "path" ), "notes.txt" )
                ]
            )
        , test "the bead, every text sample is a shown bead in the flow with a description, a design, acceptance criteria and notes" <|
            \_ ->
                shown
                    |> byCaption "bead, every text"
                    |> Query.find [ class "guide-flow" ]
                    |> Query.find [ dataPiece "bead-panel" ]
                    |> Expect.all
                        [ Query.has [ dataState "shown" ]
                        , Query.find [ dataPart "description" ] >> Query.has [ exactText "Carts are kept a day." ]
                        , Query.find [ dataPart "design" ] >> Query.has [ exactText "The server keeps the cart." ]
                        , Query.find [ dataPart "acceptance-criteria" ] >> Query.has [ exactText "A reload keeps the cart." ]
                        , Query.find [ dataPart "notes" ] >> Query.has [ exactText "The owner picked one day." ]
                        ]
        , describe "Close on a new bead panel section sample sends the guide's one message, which changes nothing"
            (List.map
                (\caption ->
                    test caption <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> Query.find [ dataPart "close" ]
                                |> Event.simulate Event.click
                                |> Event.expect ()
                )
                [ "bead loading", "file loading", "bead, every text" ]
            )
        ]
