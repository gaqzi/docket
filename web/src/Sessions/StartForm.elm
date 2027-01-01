module Sessions.StartForm exposing (Context, Msg(..), State, askProjects, decoder, encode, focusStartForm, forReport, init, needsProjects, outsideStartForm, reportStep, restored, startAsk, startBox, startButton, update, viewStart, withForm)

{-| The form that starts a session: its messages, how they are handled, how it
is saved and how it and the button that opens it are drawn. The rules of a
start are Start.elm's, which other components use without the form.
-}

import Browser.Dom as Dom
import Connection.Effect exposing (Effect(..))
import Connection.Requests as Requests
import Html exposing (Html, button, div, fieldset, input, label, legend, option, select, span, text, textarea)
import Html.Attributes exposing (attribute, checked, class, disabled, id, name, placeholder, selected, tabindex, type_, value)
import Html.Events exposing (onCheck, onClick, onInput)
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Kit.Controls exposing (boolText, ifElse, keycapOf, unsentLabel)
import Kit.Keys as Keys
import Kit.Ports as Ports
import Kit.ReportStep as ReportStep
import Sessions.Presets as Presets
import State.Changes.Change as Change
import State.Changes.Start as Start
import State.Changes.StartModel as StartModel
import Task


{-| The start and its form. advanced says that the fold Advanced was opened on
the form, which also is open while the tick in it is set.
-}
type alias State =
    { form : Start.State, advanced : Bool }


{-| The start form's state with this form. A hidden form that this shows has
the fold Advanced closed.
-}
withForm : Start.State -> State -> State
withForm form state =
    { state | form = form, advanced = state.advanced && state.form.shown }


{-| What the form reads of the page.
-}
type alias Context =
    { page : String }


type Msg
    = StartOpened
    | StartClosed
    | ProjectsLoaded (Result String { projects : List String, mode : String })
    | StartProjectPicked String
    | StartModePicked String
    | StartPromptTyped String
    | StartModelPicked String
    | StartPresetPicked String
    | StartAdvancedToggled
    | StartWithoutDirenvPicked Bool
    | StartSubmitted


{-| The form as the page's storage holds it.
-}
init : String -> State
init stored =
    { form = Start.fromStorage stored, advanced = False }


{-| The form as a filed report holds it.
-}
forReport : State -> State
forReport state =
    { state | form = Start.forReport state.form }


{-| The form of a restored page, given the live page's.
-}
restored : State -> State -> State
restored live saved =
    { saved | form = Start.restored live.form saved.form }


update : Context -> Msg -> State -> ( State, List (Effect Msg) )
update context msg state =
    let
        with : Start.State -> State
        with form =
            { state | form = form }
    in
    case msg of
        StartOpened ->
            let
                opened : Start.State
                opened =
                    Start.open state.form
            in
            -- A focused link or button would keep the first field, drawn once the
            -- projects arrive, from taking the focus.
            ( { form = opened, advanced = False }, [ askProjects context.page, Do (Ports.releaseFocus ()), focusStartForm opened ] )

        StartClosed ->
            ( with (Start.close state.form), [] )

        ProjectsLoaded answer ->
            ( with (Start.listed answer state.form), focusFirstListed state.form )

        StartProjectPicked project ->
            ( with (Start.pickProject project state.form), [] )

        StartModePicked mode ->
            ( with (Start.pickMode mode state.form), [] )

        StartModelPicked model ->
            ( with (Start.pickModel model state.form), [] )

        StartPresetPicked name ->
            ( with (Presets.named name |> Maybe.map (\preset -> Start.fill preset state.form) |> Maybe.withDefault state.form), [] )

        StartPromptTyped prompt ->
            ( with (Start.typePrompt prompt state.form), [] )

        StartAdvancedToggled ->
            ( { state | advanced = not state.advanced }, [] )

        StartWithoutDirenvPicked ticked ->
            -- The pick is made in the open fold, which unticking does not close.
            ( { form = Start.tickWithoutDirenv ticked state.form, advanced = True }, [] )

        StartSubmitted ->
            let
                ( submitted, pending ) =
                    Start.submit context.page state.form
            in
            ( with submitted
            , pending |> Maybe.map (SendStart >> List.singleton) |> Maybe.withDefault []
            )


reportStep : Msg -> ReportStep.Step
reportStep msg =
    case msg of
        StartOpened ->
            ReportStep.Listed "StartOpened"

        StartClosed ->
            ReportStep.Listed "StartClosed"

        ProjectsLoaded _ ->
            ReportStep.Listed "ProjectsLoaded"

        StartProjectPicked _ ->
            ReportStep.Listed "StartProjectPicked"

        StartModePicked _ ->
            ReportStep.Listed "StartModePicked"

        StartModelPicked _ ->
            ReportStep.Listed "StartModelPicked"

        StartPresetPicked _ ->
            ReportStep.Listed "StartPresetPicked"

        StartPromptTyped _ ->
            ReportStep.Typing "StartPromptTyped"

        StartAdvancedToggled ->
            ReportStep.Listed "StartAdvancedToggled"

        StartWithoutDirenvPicked _ ->
            ReportStep.Listed "StartWithoutDirenvPicked"

        StartSubmitted ->
            ReportStep.Listed "StartSubmitted"


{-| The start form and its start; nothing when it holds nothing.
-}
encode : State -> List ( String, Encode.Value )
encode state =
    (Start.encode state.form
        |> Maybe.map (\value -> [ ( "start", value ) ])
        |> Maybe.withDefault []
    )
        ++ (if state.advanced then
                [ ( "startAdvanced", Encode.bool True ) ]

            else
                []
           )


{-| Reads back what encode wrote; a page saved without a start has an empty
form.
-}
decoder : Decoder State
decoder =
    Decode.map2 State
        (Decode.oneOf [ Decode.field "start" Start.decoder, Decode.succeed Start.empty ])
        (Decode.oneOf [ Decode.field "startAdvanced" Decode.bool, Decode.succeed False ])


{-| Whether the reply to a start leaves the form open without its projects: a
refusal opens it, and a held start given back leaves it shown with none waiting.
-}
needsProjects : Change.Reply -> Start.State -> Bool
needsProjects reply start =
    let
        opened : Bool
        opened =
            case reply of
                Change.Refused _ ->
                    True

                _ ->
                    start.shown && start.wait == Nothing
    in
    opened && Start.unlisted start


{-| The request that sends this start. attempt is the page's: what sends a
request under an id, by which its reply is told.
-}
startAsk : (String -> Requests.Request -> Effect msg) -> String -> Start.Pending -> Effect msg
startAsk attempt page start =
    attempt start.id (Requests.startRequest page start.id { project = start.project, mode = start.mode, startModel = start.startModel, prompt = Start.firstPrompt start, withoutDirenv = start.withoutDirenv })


askProjects : String -> Effect Msg
askProjects page =
    Ask (Requests.projectsRequest page) (Requests.projectsResult >> ProjectsLoaded)


{-| Succeeds only when the key event's target is neither the start form itself,
which holds the focus while its start waits, nor its button Advanced or its
checkbox, which Keys.outsideFields does not take for fields.
-}
outsideStartForm : Decoder ()
outsideStartForm =
    Decode.oneOf [ Decode.at [ "target", "id" ] Decode.string, Decode.succeed "" ]
        |> Decode.andThen
            (\target ->
                if List.member target [ "start-box", "start-advanced", "start-without-direnv" ] then
                    Decode.fail "the start form has the focus"

                else
                    Decode.succeed ()
            )


{-| Focuses the opened start form: its first field, or the form itself while
its start waits and no field can be changed.
-}
focusStartForm : Start.State -> Effect msg
focusStartForm start =
    Do
        (Task.attempt (\_ -> ())
            (Dom.focus
                (if start.wait == Nothing then
                    "start-first-field"

                 else
                    "start-box"
                )
            )
        )


{-| Focuses the first field when the projects arrive for a form that was opened
without any to choose from. A form that holds a refusal may have opened by
itself, so its focus is left alone.
-}
focusFirstListed : Start.State -> List (Effect msg)
focusFirstListed before =
    if before.shown && before.wait == Nothing && before.refused == Nothing && before.beads == Nothing && Start.unlisted before then
        [ Do (Ports.focusUnmoved "start-first-field") ]

    else
        []


{-| The button that opens the start form, marked while a start waits out of
sight.
-}
startButton : { unsent : Bool, onOpen : msg } -> Html msg
startButton config =
    button
        [ id "start-button"
        , class "start-button"
        , attribute "data-piece" "start-button"
        , attribute "data-state" "default"
        , onClick config.onOpen
        ]
        (text "Start a session"
            :: keycapOf Keys.StartSession
            ++ (if config.unsent then
                    [ span [ attribute "data-part" "unsent", class "unsent" ] [ text (unsentLabel False) ] ]

                else
                    []
               )
        )


{-| The start form; an empty node while it is hidden.
-}
viewStart : (Msg -> msg) -> State -> Html msg
viewStart toMsg state =
    let
        start : Start.State
        start =
            state.form
    in
    if start.shown then
        startBox
            { projects = start.projects
            , project = start.project
            , mode = start.mode
            , startModel = start.startModel
            , prompt = start.prompt
            , advanced = state.advanced
            , withoutDirenv = start.withoutDirenv
            , beads = start.beads
            , waiting = start.wait /= Nothing
            , kept = start.kept
            , refused =
                if start.blank then
                    Just "a first prompt is needed"

                else
                    start.refused
            , held = List.map (\refusal -> { project = refusal.start.project, why = refusal.why }) start.held
            , onProject = StartProjectPicked >> toMsg
            , onMode = StartModePicked >> toMsg
            , onModel = StartModelPicked >> toMsg
            , onPrompt = StartPromptTyped >> toMsg
            , onPreset = StartPresetPicked >> toMsg
            , onAdvanced = toMsg StartAdvancedToggled
            , onWithoutDirenv = StartWithoutDirenvPicked >> toMsg
            , onSubmit = toMsg StartSubmitted
            , onClose = toMsg StartClosed
            }

    else
        text ""


{-| The form that starts a session: a project, a mode, a model and a first
prompt. While
its start waits for docket nothing on it can be changed or sent.

A form on beads names their project instead of offering a choice, and with no
bead left cannot be sent. Each held refused start has a line.

The tick "Start without direnv" is in the fold Advanced, which advanced opens.
While the box is ticked the fold is open and cannot be closed.

-}
startBox :
    { projects : Result String (List String)
    , project : String
    , mode : String
    , startModel : String
    , prompt : String
    , advanced : Bool
    , withoutDirenv : Bool
    , beads : Maybe (List String)
    , waiting : Bool
    , kept : Bool
    , refused : Maybe String
    , held : List { project : String, why : String }
    , onProject : String -> msg
    , onMode : String -> msg
    , onModel : String -> msg
    , onPrompt : String -> msg
    , onPreset : String -> msg
    , onAdvanced : msg
    , onWithoutDirenv : Bool -> msg
    , onSubmit : msg
    , onClose : msg
    }
    -> Html msg
startBox config =
    let
        unfolded : Bool
        unfolded =
            config.advanced || config.withoutDirenv

        choice : List (Html.Attribute msg) -> String -> String -> (String -> msg) -> String -> Html msg
        choice extra group chosen onPick option =
            label []
                [ input
                    ([ type_ "radio"
                     , name group
                     , value option
                     , checked (option == chosen)
                     , disabled config.waiting
                     , onClick (onPick option)
                     ]
                        ++ extra
                    )
                    []
                , text option
                ]

        firstField : Bool -> List (Html.Attribute msg)
        firstField isFirst =
            if isFirst then
                [ id "start-first-field" ]

            else
                []
    in
    div
        [ id "start-box"
        , class "start-box"
        , attribute "data-piece" "start-box"
        , attribute "data-state" "default"

        -- A waiting form has no field to focus and takes the focus itself.
        , tabindex -1
        ]
        ([ fieldset []
            (legend [] [ text "Project" ]
                :: (if config.beads == Nothing then
                        projectChoices (choice (firstField True)) (choice []) config

                    else
                        [ div [ attribute "data-part" "project" ] [ text config.project ] ]
                   )
            )
         , fieldset []
            (legend [] [ text "Mode" ]
                :: List.indexedMap
                    (\index -> choice (firstField (index == 0 && config.beads /= Nothing)) "start-mode" config.mode config.onMode)
                    [ "auto", "bypassPermissions" ]
            )
         , label [ class "model" ]
            [ text "Model"
            , select [ id "start-model", disabled config.waiting, onInput config.onModel ]
                (List.map
                    -- A select's own value is set before its options are there.
                    (\model -> option [ value model.value, selected (model.value == config.startModel) ] [ text model.name ])
                    StartModel.offered
                )
            ]
         , if config.beads == Nothing then
            label [ class "preset" ]
                [ text "Preset"
                , select [ value "", disabled config.waiting, onInput config.onPreset ]
                    (option [ value "" ] [ text "Pick a preset" ]
                        :: List.map (\preset -> option [ value preset.name ] [ text preset.name ]) Presets.all
                    )
                ]

           else
            text ""
         , textarea
            [ id "start-prompt"
            , attribute "aria-label" "First prompt"
            , placeholder "First prompt"
            , value config.prompt
            , disabled config.waiting
            , onInput config.onPrompt
            ]
            []
         , div [ class "advanced" ]
            (button
                [ id "start-advanced"
                , attribute "aria-expanded" (boolText unfolded)
                , disabled config.withoutDirenv
                , onClick config.onAdvanced
                ]
                [ span [ attribute "aria-hidden" "true" ] [ text (ifElse unfolded "▾ " "▸ ") ], text "Advanced" ]
                :: (if unfolded then
                        [ label []
                            [ input [ id "start-without-direnv", type_ "checkbox", checked config.withoutDirenv, disabled config.waiting, onCheck config.onWithoutDirenv ] []
                            , text "Start without direnv"
                            ]
                        ]

                    else
                        []
                   )
            )
         , button [ id "start-submit", attribute "data-part" "submit", disabled (config.waiting || config.beads == Just []), onClick config.onSubmit ] [ text "Start" ]
         , button [ id "start-close", attribute "data-part" "close", onClick config.onClose ] [ text "Close" ]
         , if config.waiting then
            div [ attribute "data-part" "unsent", class "unsent" ] [ text (unsentLabel False) ]

           else
            text ""
         , case config.refused of
            Just why ->
                div [ attribute "data-part" "refused", class "refused" ] [ text why ]

            Nothing ->
                text ""
         , if config.kept then
            div [ attribute "data-part" "kept" ] [ text "Your unsent start is still here" ]

           else
            text ""
         ]
            ++ List.map
                (\held -> div [ attribute "data-part" "held", class "refused" ] [ text ("A start in " ++ held.project ++ " was refused: " ++ held.why) ])
                config.held
        )


{-| The start form's project choices, the first drawn by first, and why there are
none to choose from.
-}
projectChoices :
    (String -> String -> (String -> msg) -> String -> Html msg)
    -> (String -> String -> (String -> msg) -> String -> Html msg)
    ->
        { a
            | projects : Result String (List String)
            , project : String
            , waiting : Bool
            , onProject : String -> msg
        }
    -> List (Html msg)
projectChoices first rest config =
    let
        listed : List String
        listed =
            Result.withDefault [] config.projects

        -- A waiting start shows its project even when the list does not.
        offered : List String
        offered =
            if config.waiting && not (List.member config.project listed) then
                listed ++ [ config.project ]

            else
                listed
    in
    List.indexedMap
        (\index ->
            (if index == 0 then
                first

             else
                rest
            )
                "start-project"
                config.project
                config.onProject
        )
        offered
        ++ (case config.projects of
                Ok _ ->
                    []

                Err why ->
                    [ div [ class "refused" ] [ text why ] ]
           )
