module Page.Guide.StartFormTest exposing (captions, suite)

import Expect
import Html.Attributes
import Page.Guide.Samples exposing (byCaption, disabledAttribute, shown)
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, containing, exactText, id, tag, text)
import TestQuery exposing (dataPart, dataPiece)


{-| The section's samples, in the order the guide draws them.
-}
captions : List String
captions =
    [ "start button, not sent yet"
    , "start form"
    , "start form, not sent yet"
    , "start form, kept as it was"
    , "start form, refused"
    , "start form, no projects"
    , "start form, on beads"
    , "start form, no bead left"
    , "start form, earlier start refused"
    , "start form, Advanced open"
    , "start form, without direnv"
    ]


suite : Test
suite =
    describe "Guide.view"
        [ test "the start button, not sent yet sample is the start button marked as not sent yet" <|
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
        , describe "a start form sample that offers projects has the preset dropdown"
            (List.map
                (\caption ->
                    test caption <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> Query.find [ tag "label", containing [ exactText "Preset" ] ]
                                |> Query.find [ tag "select" ]
                                |> Query.has [ exactText "Review reports" ]
                )
                [ "start form", "start form, not sent yet", "start form, refused", "start form, no projects", "start form, earlier start refused" ]
            )
        , describe "a start form sample has the model dropdown, with Sonnet chosen"
            (List.map
                (\caption ->
                    test caption <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> Query.find [ tag "label", containing [ exactText "Model" ] ]
                                |> Query.find [ tag "option", attribute (Html.Attributes.selected True) ]
                                |> Query.has [ exactText "Sonnet" ]
                )
                startForms
            )
        , test "the start form sample holds the first prompt and nothing disabled, marked or refused" <|
            \_ ->
                shown
                    |> byCaption "start form"
                    |> Expect.all
                        [ Query.find [ tag "textarea" ] >> Query.has [ attribute (Html.Attributes.value "Fix the fonts") ]
                        , Query.findAll [ radio "start-mode", attribute (Html.Attributes.value "bypassPermissions") ] >> Query.count (Expect.equal 1)
                        , Query.findAll [ disabledAttribute ] >> Query.count (Expect.equal 0)
                        , Query.hasNot [ dataPart "unsent" ]
                        , Query.hasNot [ dataPart "refused" ]
                        , Query.hasNot [ dataPart "held" ]
                        ]
        , test "the start form sample shows the fold Advanced closed" <|
            \_ ->
                shown
                    |> byCaption "start form"
                    |> Expect.all
                        [ Query.find [ id "start-advanced" ] >> Query.has [ attribute (Html.Attributes.attribute "aria-expanded" "false") ]
                        , Query.findAll [ checkbox ] >> Query.count (Expect.equal 0)
                        ]
        , test "the start form, Advanced open sample shows the fold open with the box unticked" <|
            \_ ->
                shown
                    |> byCaption "start form, Advanced open"
                    |> Expect.all
                        [ Query.find [ id "start-advanced" ] >> Query.has [ attribute (Html.Attributes.attribute "aria-expanded" "true") ]
                        , Query.find [ checkbox ] >> Query.hasNot [ isChecked ]
                        ]
        , test "the start form, without direnv sample shows the fold Advanced open with the box ticked" <|
            \_ ->
                shown
                    |> byCaption "start form, without direnv"
                    |> Expect.all
                        [ Query.find [ id "start-advanced" ] >> Query.has [ attribute (Html.Attributes.attribute "aria-expanded" "true") ]
                        , Query.find [ checkbox ] >> Query.has [ isChecked ]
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
        , test "submitting a start form sample sends the guide's one message and keeps the browser from loading a page" <|
            \_ ->
                shown
                    |> byCaption "start form"
                    |> Query.find [ tag "form" ]
                    |> Event.simulate Event.submit
                    |> Expect.all [ Event.expect (), Event.expectPreventDefault ]
        ]


startForms : List String
startForms =
    [ "start form"
    , "start form, not sent yet"
    , "start form, kept as it was"
    , "start form, refused"
    , "start form, no projects"
    , "start form, on beads"
    , "start form, no bead left"
    , "start form, earlier start refused"
    , "start form, Advanced open"
    , "start form, without direnv"
    ]


radio : String -> Test.Html.Selector.Selector
radio group =
    Test.Html.Selector.all [ tag "input", attribute (Html.Attributes.type_ "radio"), attribute (Html.Attributes.name group) ]


checkbox : Test.Html.Selector.Selector
checkbox =
    Test.Html.Selector.all [ tag "input", attribute (Html.Attributes.type_ "checkbox") ]


isChecked : Test.Html.Selector.Selector
isChecked =
    attribute (Html.Attributes.checked True)
