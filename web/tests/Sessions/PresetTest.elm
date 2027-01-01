module Sessions.PresetTest exposing (suite)

{-| What picking a preset puts in the start form.
-}

import Expect
import Html.Attributes
import Main
import Page.Page as Page
import Sessions.StartFixtures exposing (body, choices, filled, form, formTick, frozen, listed, listing, selected, start, starts, tickDirenv, valued)
import Sessions.StartForm as StartForm
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, checked, class, containing, disabled, exactText, id, tag)
import TestPage exposing (apply)


suite : Test
suite =
    describe "a preset of the start form"
        [ test "picking Review reports sends a start in docket with its prompt and the mode then picked" <|
            \_ ->
                starts (apply [ opened, listed, picked, Page.StartFormMsg (StartForm.StartModePicked "auto") ] start) submitted
                    |> List.map .body
                    |> Expect.equal [ Just (body reviewPrompt) ]
        , test "typed text stays, a blank line below the preset's, as a command runs only from the start" <|
            \_ ->
                apply [ opened, listed, typed "Only r12.", picked ] start
                    |> holds (reviewPrompt ++ "\n\nOnly r12.")
        , test "is picked from a dropdown labelled Preset that stands right above the first prompt and offers no pick first" <|
            \_ ->
                apply [ opened, listed ] start
                    |> form
                    |> Query.children []
                    |> Expect.all
                        [ Query.index 3
                            >> Expect.all
                                [ Query.has [ tag "label", containing [ exactText "Preset" ] ]
                                , Query.find [ tag "select" ]
                                    >> Expect.all
                                        [ Query.findAll [ tag "option" ]
                                            >> Expect.all
                                                [ Query.count (Expect.equal 2)
                                                , Query.index 0 >> Query.has [ valued "", exactText "Pick a preset" ]
                                                , Query.index 1 >> Query.has [ valued "Review reports", exactText "Review reports" ]
                                                ]
                                        ]
                                ]
                        , Query.index 4 >> Query.has [ id "start-prompt" ]
                        ]
        , test "a pick in the dropdown picks that preset" <|
            \_ ->
                apply [ opened, listed ] start
                    |> form
                    |> dropdown
                    |> Event.simulate (Event.input "Review reports")
                    |> Event.expect picked
        , test "cannot be picked while a start waits" <|
            \_ ->
                apply [ Page.StartFormMsg StartForm.StartSubmitted ] filled
                    |> form
                    |> dropdown
                    |> Query.has [ disabled True ]
        , test "is not offered on the form opened on ticked beads" <|
            \_ ->
                selected
                    |> form
                    |> Expect.all
                        [ Query.findAll [ class "preset" ] >> Query.count (Expect.equal 0)
                        , Query.hasNot [ exactText "Preset" ]
                        ]
        , test "picking one starts nothing" <|
            \_ ->
                Main.requestsFor filled picked
                    |> Expect.equal []
        , test "leaves the tick Start without direnv as it was" <|
            \_ ->
                apply [ tickDirenv, picked ] filled
                    |> formTick True
        , test "leaves the model as it was picked" <|
            \_ ->
                apply [ opened, listed, Page.StartFormMsg (StartForm.StartModelPicked "opus"), picked ] start
                    |> form
                    |> Query.find [ id "start-model" ]
                    |> Query.find [ tag "option", attribute (Html.Attributes.selected True) ]
                    |> Query.has [ valued "opus" ]
        , test "leaves the mode as it was picked" <|
            \_ ->
                apply [ opened, listed, Page.StartFormMsg (StartForm.StartModePicked "bypassPermissions"), picked ] start
                    |> form
                    |> Query.find [ valued "bypassPermissions" ]
                    |> Query.has [ checked True ]
        , test "changes nothing on a form whose start waits" <|
            \_ ->
                apply [ Page.StartFormMsg StartForm.StartSubmitted, picked ] filled
                    |> frozen
        , test "picked with another project chosen, chooses docket" <|
            \_ ->
                apply [ opened, listed, Page.StartFormMsg (StartForm.StartProjectPicked "shop"), picked ] start
                    |> projectChosen "docket"
        , test "with docket not among the projects, fills in the prompt and leaves the project" <|
            \_ ->
                apply [ opened, listing [ "shop", "docket-web" ] "", Page.StartFormMsg (StartForm.StartProjectPicked "shop"), picked ] start
                    |> Expect.all [ holds reviewPrompt, projectChosen "shop" ]
        , test "before the projects have come, fills in the prompt and chooses no project" <|
            \_ ->
                apply [ opened, picked, listed ] start
                    |> Expect.all [ holds reviewPrompt, form >> choices "start-project" >> Query.each (Query.hasNot [ checked True ]) ]
        , test "a first prompt of spaces and empty lines only is replaced" <|
            \_ ->
                apply [ opened, listed, typed "  \n\n ", picked ] start
                    |> holds reviewPrompt
        , test "picking it again after writing above its text moves that text to the start, and holds it once" <|
            \_ ->
                apply [ opened, listed, typed ("Only r12.\n\n" ++ reviewPrompt), picked ] start
                    |> holds (reviewPrompt ++ "\n\nOnly r12.")
        , test "with more typed on the same line as its text, leaves the first prompt as it is" <|
            \_ ->
                apply [ opened, listed, typed (reviewPrompt ++ " Only r12."), picked ] start
                    |> holds (reviewPrompt ++ " Only r12.")
        , test "after an edit inside its text, puts the whole text on top and keeps the edited copy below" <|
            \_ ->
                let
                    edited : String
                    edited =
                        String.replace "open reports" "new reports" reviewPrompt
                in
                apply [ opened, listed, typed edited, picked ] start
                    |> holds (reviewPrompt ++ "\n\n" ++ edited)
        , test "picking it again leaves the first prompt holding its text once" <|
            \_ ->
                apply [ opened, listed, typed "Only r12.", picked, picked ] start
                    |> holds (reviewPrompt ++ "\n\nOnly r12.")
        ]


{-| The dropdown Preset of the form.
-}
dropdown : Query.Single msg -> Query.Single msg
dropdown =
    Query.find [ class "preset" ] >> Query.find [ tag "select" ]


opened : Page.Msg
opened =
    Page.StartFormMsg StartForm.StartOpened


picked : Page.Msg
picked =
    Page.StartFormMsg (StartForm.StartPresetPicked "Review reports")


submitted : Page.Msg
submitted =
    Page.StartFormMsg StartForm.StartSubmitted


reviewPrompt : String
reviewPrompt =
    "/bjornstack:story-definition Review the open reports with the review-reports skill and define their stories with story-definition. Prepare them to be scheduled by docket."


typed : String -> Page.Msg
typed =
    StartForm.StartPromptTyped >> Page.StartFormMsg


holds : String -> Page.Model -> Expect.Expectation
holds firstPrompt =
    form >> Query.find [ id "start-prompt" ] >> Query.has [ valued firstPrompt ]


projectChosen : String -> Page.Model -> Expect.Expectation
projectChosen project =
    form >> Query.find [ valued project ] >> Query.has [ checked True ]
