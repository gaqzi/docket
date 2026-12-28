module Page.Guide.StartFormTest exposing (captions, suite)

import Expect
import Html.Attributes
import Page.Guide.Samples exposing (byCaption, disabledAttribute, shown)
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, containing, exactText, tag, text)
import TestQuery exposing (dataPart, dataPiece)


{-| The section's samples, in the order the guide draws them.
-}
captions : List String
captions =
    [ "start button, not sent yet"
    , "start form"
    , "start form, not sent yet"
    , "start form, refused"
    , "start form, no projects"
    , "start form, on beads"
    , "start form, no bead left"
    , "start form, earlier start refused"
    ]


suite : Test
suite =
    describe "Guide.view"
        [ test "the Start form section holds its eight samples, and the Keycap section follows it" <|
            \_ ->
                shown
                    |> Query.children []
                    |> Expect.all
                        [ Query.index 18 >> Query.findAll [ tag "figure" ] >> Query.count (Expect.equal 8)
                        , Query.index 19 >> Query.has [ tag "h3", exactText "Keycap" ]
                        ]
        , test "the start button, not sent yet sample is the start button marked as not sent yet" <|
            \_ ->
                shown
                    |> byCaption "start button, not sent yet"
                    |> Query.find [ dataPiece "start-button" ]
                    |> Expect.all
                        [ Query.has [ text "Start a session" ]
                        , Query.find [ dataPart "unsent" ] >> Query.has [ exactText "Not sent yet" ]
                        ]
        , describe "a start form sample is a start box in a form of its own, in the flow, with one mode chosen of both"
            (List.map
                (\caption ->
                    test caption <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> Query.find [ class "guide-flow" ]
                                |> Expect.all
                                    [ Query.findAll [ tag "form" ] >> Query.count (Expect.equal 1)
                                    , Query.find [ tag "form" ]
                                        >> Query.find [ dataPiece "start-box" ]
                                        >> Expect.all
                                            [ Query.findAll [ radio "start-mode" ]
                                                >> Query.count (Expect.equal 2)
                                            , Query.findAll [ radio "start-mode", isChecked ]
                                                >> Query.count (Expect.equal 1)
                                            , Query.has [ exactText "auto" ]
                                            , Query.has [ exactText "bypassPermissions" ]
                                            , Query.find [ dataPart "submit" ] >> Query.has [ exactText "Start" ]
                                            , Query.find [ dataPart "close" ] >> Query.has [ exactText "Close" ]
                                            ]
                                    ]
                )
                startForms
            )
        , describe "a start form sample that offers projects offers docket and shop, with docket chosen"
            (List.map
                (\caption ->
                    test caption <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> Expect.all
                                    [ Query.findAll [ radio "start-project" ]
                                        >> Expect.all
                                            [ Query.count (Expect.equal 2)
                                            , Query.index 0 >> Query.has [ attribute (Html.Attributes.value "docket"), isChecked ]
                                            , Query.index 1 >> Query.has [ attribute (Html.Attributes.value "shop") ]
                                            ]
                                    , Query.findAll [ radio "start-project", isChecked ] >> Query.count (Expect.equal 1)
                                    , Query.has [ exactText "docket" ]
                                    , Query.has [ exactText "shop" ]
                                    ]
                )
                [ "start form", "start form, not sent yet", "start form, refused", "start form, earlier start refused" ]
            )
        , test "the start form sample holds the first prompt and nothing disabled, marked or refused" <|
            \_ ->
                shown
                    |> byCaption "start form"
                    |> Expect.all
                        [ Query.find [ tag "textarea" ] >> Query.has [ attribute (Html.Attributes.value "Fix the fonts") ]
                        , Query.findAll [ disabledAttribute ] >> Query.count (Expect.equal 0)
                        , Query.hasNot [ dataPart "unsent" ]
                        , Query.hasNot [ dataPart "refused" ]
                        , Query.hasNot [ dataPart "held" ]
                        ]
        , test "the start form, not sent yet sample is marked, with its choices, prompt and Start disabled and Close not" <|
            \_ ->
                shown
                    |> byCaption "start form, not sent yet"
                    |> Expect.all
                        [ Query.find [ dataPart "unsent" ] >> Query.has [ exactText "Not sent yet" ]
                        , Query.findAll [ tag "input", disabledAttribute ] >> Query.count (Expect.equal 4)
                        , Query.find [ tag "textarea" ] >> Query.has [ attribute (Html.Attributes.value "Fix the fonts"), disabledAttribute ]
                        , Query.find [ dataPart "submit" ] >> Query.has [ disabledAttribute ]
                        , Query.find [ dataPart "close" ] >> Query.hasNot [ disabledAttribute ]
                        ]
        , test "the start form, refused sample reads why" <|
            \_ ->
                shown
                    |> byCaption "start form, refused"
                    |> Expect.all
                        [ Query.find [ dataPart "refused" ] >> Query.has [ exactText "docket is stopping" ]
                        , Query.findAll [ disabledAttribute ] >> Query.count (Expect.equal 0)
                        ]
        , test "the start form, no projects sample reads why there are none to choose" <|
            \_ ->
                shown
                    |> byCaption "start form, no projects"
                    |> Expect.all
                        [ Query.findAll [ radio "start-project" ] >> Query.count (Expect.equal 0)
                        , Query.find [ tag "fieldset", containing [ tag "legend", exactText "Project" ] ]
                            >> Query.has [ class "refused", exactText "docket is stopping" ]
                        ]
        , describe "a start form on beads names their project and offers no choice of one"
            (List.map
                (\( caption, disabledStarts ) ->
                    test caption <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> Expect.all
                                    [ Query.find [ dataPart "project" ] >> Query.has [ exactText "shop" ]
                                    , Query.findAll [ radio "start-project" ] >> Query.count (Expect.equal 0)
                                    , Query.findAll [ dataPart "submit", disabledAttribute ] >> Query.count (Expect.equal disabledStarts)
                                    ]
                )
                [ ( "start form, on beads", 0 )
                , ( "start form, no bead left", 1 )
                ]
            )
        , test "the start form, earlier start refused sample reads which start was refused and why" <|
            \_ ->
                shown
                    |> byCaption "start form, earlier start refused"
                    |> Query.find [ dataPart "held" ]
                    |> Query.has [ exactText "A start in shop was refused: docket is stopping" ]
        , describe "submitting a start form sample sends the guide's one message and keeps the browser from loading a page"
            (List.map
                (\caption ->
                    test caption <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> Query.find [ tag "form" ]
                                |> Event.simulate Event.submit
                                |> Expect.all [ Event.expect (), Event.expectPreventDefault ]
                )
                startForms
            )
        , describe "what a new start sample can send is the guide's one message, which changes nothing"
            (List.map
                (\( name, ( caption, control ), sent ) ->
                    test name <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> Query.find control
                                |> Event.simulate sent
                                |> Event.expect ()
                )
                [ ( "the start button", ( "start button, not sent yet", [ dataPiece "start-button" ] ), Event.click )
                , ( "picking a project", ( "start form", [ radio "start-project", attribute (Html.Attributes.value "shop") ] ), Event.click )
                , ( "picking a mode", ( "start form", [ radio "start-mode", attribute (Html.Attributes.value "bypassPermissions") ] ), Event.click )
                , ( "typing the first prompt", ( "start form", [ tag "textarea" ] ), Event.input "more" )
                , ( "Start", ( "start form", [ dataPart "submit" ] ), Event.click )
                , ( "Close", ( "start form", [ dataPart "close" ] ), Event.click )
                ]
            )
        ]


startForms : List String
startForms =
    [ "start form"
    , "start form, not sent yet"
    , "start form, refused"
    , "start form, no projects"
    , "start form, on beads"
    , "start form, no bead left"
    , "start form, earlier start refused"
    ]


radio : String -> Test.Html.Selector.Selector
radio group =
    Test.Html.Selector.all [ tag "input", attribute (Html.Attributes.type_ "radio"), attribute (Html.Attributes.name group) ]


isChecked : Test.Html.Selector.Selector
isChecked =
    attribute (Html.Attributes.checked True)
