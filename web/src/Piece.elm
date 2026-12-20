module Piece exposing (Activity(..), Answer(..), Place(..), board, card, keycap, notice, reportBox, reportButton, send, stack)

import Board
import File exposing (File)
import Html exposing (Attribute, Html, article, button, details, div, h2, h3, input, section, span, summary, text, textarea)
import Html.Attributes exposing (attribute, class, disabled, id, multiple, placeholder, type_, value)
import Html.Events exposing (on, onClick, onInput, preventDefaultOn)
import Json.Decode as Decode


{-| How a card is answered: not yet, by picking an option, by typing, or parked.
-}
type Answer
    = Open
    | Picked String
    | Typed String
    | Parked


{-| Where the owner's attention is on a card: nowhere, on it, typing in it, or
the card to start with.
-}
type Place
    = NoPlace
    | Focused
    | Typing String
    | StartHere


{-| One card, drawn from the state and the messages it is given, never the model.
`details` says whether a detail, by its title, is shown open.
`optionDetails` is the option whose details show in a box under the options.
-}
card :
    { position : Int
    , card : Board.Card
    , answer : Answer
    , place : Place
    , details : String -> Bool
    , optionDetails : Maybe String
    , onPick : String -> msg
    , onPark : msg
    , onType : String -> msg
    , onUse : msg
    , onEnter : msg
    , onToggle : String -> Bool -> msg
    , onFocus : msg
    , onFieldFocus : msg
    , onFieldBlur : msg
    , optionKeys : List String
    , typed : String
    }
    -> Html msg
card config =
    let
        focused =
            config.place == Focused
    in
    article
        [ id ("card-" ++ config.card.id)
        , class "card"
        , attribute "data-piece" "card"
        , attribute "data-state" (stateName config.answer)
        , attribute "data-place" (placeName config.place)
        , on "focusin" (Decode.succeed config.onFocus)
        ]
        [ span [ class "gutter" ]
            (span [ class "position" ] [ text (String.fromInt config.position) ]
                :: (if config.place == Focused || config.place == StartHere then
                        [ span [ attribute "data-part" "move-keys", class "move-keys" ] [ keycap "j", keycap "k" ] ]

                    else
                        []
                   )
            )
        , div []
            ([ viewHeading config.answer config.place config.card.question
             , div [ class "why" ] [ text config.card.recommendation ]
             , div [ class "why" ] [ text config.card.why ]
             , div [ class "options" ] (List.indexedMap (viewOption config.answer config.onPick (optionKeyFor focused config.optionKeys) (hasOwnDetails config.card.details)) config.card.options)
             ]
                ++ viewOptionDetails config.card.id config.card.details config.optionDetails
                ++ viewTyped config.answer
                ++ [ div [ class "actions" ]
                        ([ button [ onClick config.onPark ] (keycapIf focused "p" ++ [ text "park" ])
                         , input (id ("answer-" ++ config.card.id) :: placeholder (answerPlaceholder focused) :: onInput config.onType :: onEnter config.onEnter :: on "focus" (Decode.succeed config.onFieldFocus) :: on "blur" (Decode.succeed config.onFieldBlur) :: [ value (fieldText config) ]) []
                         , button [ onClick config.onUse ] [ text "Use" ]
                         ]
                            ++ viewHints config.place (not (List.isEmpty config.card.details))
                        )
                   ]
                ++ List.map (viewDetail config.details config.onToggle) config.card.details
            )
        ]


{-| A key drawn as a keycap, for the keys that work where the owner is.
-}
keycap : String -> Html msg
keycap label =
    span
        [ class "k"
        , attribute "data-piece" "keycap"
        , attribute "data-state" "default"
        , attribute "aria-hidden" "true"
        ]
        [ text label ]


keycapIf : Bool -> String -> List (Html msg)
keycapIf shown label =
    if shown then
        [ keycap label ]

    else
        []


optionKeyFor : Bool -> List String -> Int -> Maybe String
optionKeyFor focused keys index =
    if focused then
        List.head (List.drop index keys)

    else
        Nothing


answerPlaceholder : Bool -> String
answerPlaceholder focused =
    if focused then
        "Or type an answer (t)"

    else
        "Or type an answer"


viewHints : Place -> Bool -> List (Html msg)
viewHints place hasDetails =
    case place of
        Focused ->
            (if hasDetails then
                [ viewHint "d" "details" ]

             else
                []
            )
                ++ [ viewHint "u" "go back" ]

        Typing _ ->
            [ viewHint "Enter" "use", viewHint "Esc" "leave" ]

        _ ->
            []


viewHint : String -> String -> Html msg
viewHint key meaning =
    span [ attribute "data-part" "hint", class "hint" ] [ keycap key, text meaning ]


stateName : Answer -> String
stateName answer =
    case answer of
        Open ->
            "open"

        Picked _ ->
            "answered, picked"

        Typed _ ->
            "answered, typed"

        Parked ->
            "parked"


placeName : Place -> String
placeName place =
    case place of
        NoPlace ->
            "none"

        Focused ->
            "focused"

        Typing _ ->
            "typing"

        StartHere ->
            "start here"


fieldText : { a | place : Place, typed : String } -> String
fieldText config =
    case config.place of
        Typing text_ ->
            text_

        _ ->
            config.typed


onEnter : msg -> Attribute msg
onEnter msg =
    preventDefaultOn "keydown"
        (Decode.field "key" Decode.string
            |> Decode.andThen
                (\key ->
                    if key == "Enter" then
                        Decode.succeed ( msg, True )

                    else
                        Decode.fail "not Enter"
                )
        )


viewPlaceTag : Place -> List (Html msg)
viewPlaceTag place =
    case place of
        Typing _ ->
            [ viewTag "Typing" ]

        StartHere ->
            [ viewTag "Start here" ]

        _ ->
            []


viewTag : String -> Html msg
viewTag label =
    span [ attribute "data-part" "tag", class "tag" ] [ text label ]


viewHeading : Answer -> Place -> String -> Html msg
viewHeading answer place question =
    case answer of
        Open ->
            div []
                (span [ attribute "data-part" "question", class "question" ] [ text question ]
                    :: viewPlaceTag place
                )

        Picked _ ->
            div [] [ viewQuestion "question" question, viewAnswered ]

        Typed _ ->
            div [] [ viewQuestion "question" question, viewAnswered ]

        Parked ->
            div []
                [ viewQuestion "question question-parked" question
                , viewTag "parked"
                ]


viewQuestion : String -> String -> Html msg
viewQuestion classes question =
    span [ attribute "data-part" "question", class classes ] [ text question ]


viewAnswered : Html msg
viewAnswered =
    span [ class "answered-label" ] [ text "Answered" ]


hasOwnDetails : List Board.Detail -> String -> Bool
hasOwnDetails allDetails option =
    List.any (\d -> d.option == Just option) allDetails


viewOption : Answer -> (String -> msg) -> (Int -> Maybe String) -> (String -> Bool) -> Int -> String -> Html msg
viewOption answer onPick keyAt ownDetails index option =
    let
        keys =
            case keyAt index of
                Just letter ->
                    if ownDetails option then
                        [ keycap letter, keycap ("Shift " ++ letter) ]

                    else
                        [ keycap letter ]

                Nothing ->
                    []

        label =
            if index == 0 then
                option ++ " (suggested)"

            else
                option
    in
    case answer of
        Picked picked ->
            if option == picked then
                button [ class "option option-picked", onClick (onPick option) ] (keys ++ [ text (label ++ " ✓") ])

            else
                button [ class "option option-dimmed", onClick (onPick option) ] (keys ++ [ text label ])

        _ ->
            button [ class "option", onClick (onPick option) ] (keys ++ [ text label ])


viewTyped : Answer -> List (Html msg)
viewTyped answer =
    case answer of
        Typed typed ->
            [ div [ class "chip-typed" ] [ span [ class "chip-name" ] [ text "Typed" ], text (" " ++ typed ++ " ✓") ] ]

        _ ->
            []


viewOptionDetails : String -> List Board.Detail -> Maybe String -> List (Html msg)
viewOptionDetails cardId allDetails shown =
    case shown of
        Just option ->
            [ div [ id ("option-details-" ++ cardId), attribute "data-piece" "option-details", class "option-details" ]
                (h3 [] [ text option ]
                    :: (allDetails
                            |> List.filter (\d -> d.option == Just option)
                            |> List.map (\d -> div [] [ div [ class "detail-title" ] [ text d.title ], div [] [ text d.body ] ])
                       )
                )
            ]

        Nothing ->
            []


viewDetail : (String -> Bool) -> (String -> Bool -> msg) -> Board.Detail -> Html msg
viewDetail isOpen onToggle detail =
    details
        ((if isOpen detail.title then
            [ attribute "open" "" ]

          else
            []
         )
            ++ [ on "toggle" (Decode.map (onToggle detail.title) (Decode.at [ "target", "open" ] Decode.bool)) ]
        )
        [ summary [] [ text detail.title ]
        , div [] [ text detail.body ]
        ]


{-| Whether a stack is the one the owner is working in.
-}
type Activity
    = Inactive
    | Active
    | ActiveTyping
    | StartingHere


{-| The button that sends a stack's answers, disabled while none are answered.
-}
send : { answered : Int, onSend : msg } -> Html msg
send config =
    viewSend False config


viewSend : Bool -> { answered : Int, onSend : msg } -> Html msg
viewSend keyed config =
    div
        [ class "send"
        , attribute "data-piece" "send"
        , attribute "data-state"
            (if config.answered > 0 then
                "with answers"

             else
                "nothing answered"
            )
        ]
        [ button [ disabled (config.answered == 0), onClick config.onSend ] (keycapIf keyed "Shift S" ++ [ text (sendLabel config.answered) ]) ]


sendLabel : Int -> String
sendLabel answered =
    if answered == 1 then
        "Send 1 answer"

    else
        "Send " ++ String.fromInt answered ++ " answers"


{-| One session's stack: its header, each source with its briefing and cards, and its send button.
-}
stack :
    { session : String
    , activity : Activity
    , sources : List { name : String, briefing : String, cards : List (Html msg) }
    , answered : Int
    , total : Int
    , onSend : msg
    }
    -> Html msg
stack config =
    section
        [ class "stack"
        , attribute "data-piece" "stack"
        , attribute "data-state" (activityName config.activity)
        ]
        ([ div [ class "shead" ]
            ([ h3 []
                (span [ attribute "data-part" "session" ] [ text config.session ]
                    :: viewActiveLabel config.activity
                    ++ viewStackKeys config.activity
                )
             ]
                ++ [ span [ attribute "data-part" "count", class "count" ]
                        [ text (String.fromInt config.answered ++ "/" ++ String.fromInt config.total ++ " answered") ]
                   ]
            )
         ]
            ++ List.map viewSource config.sources
            ++ [ viewSend (config.activity == Active) { answered = config.answered, onSend = config.onSend } ]
        )


activityName : Activity -> String
activityName activity =
    case activity of
        Inactive ->
            "inactive"

        Active ->
            "active"

        ActiveTyping ->
            "active"

        StartingHere ->
            "inactive"


viewActiveLabel : Activity -> List (Html msg)
viewActiveLabel activity =
    case activity of
        Active ->
            [ activeLabel ]

        ActiveTyping ->
            [ activeLabel ]

        StartingHere ->
            []

        Inactive ->
            []


activeLabel : Html msg
activeLabel =
    span [ attribute "data-part" "active-label", class "on" ] [ text "active" ]


viewStackKeys : Activity -> List (Html msg)
viewStackKeys activity =
    case activity of
        Active ->
            [ span [ attribute "data-part" "stack-keys", class "stack-keys" ] [ keycap "h", keycap "l" ] ]

        StartingHere ->
            [ span [ attribute "data-part" "stack-keys", class "stack-keys" ] [ keycap "h", keycap "l" ] ]

        ActiveTyping ->
            []

        Inactive ->
            []


viewSource : { name : String, briefing : String, cards : List (Html msg) } -> Html msg
viewSource source =
    div [ attribute "data-part" "source", class "src" ]
        (span [] [ text source.name ]
            :: List.indexedMap viewBriefingLine (String.lines source.briefing)
            ++ source.cards
        )


viewBriefingLine : Int -> String -> Html msg
viewBriefingLine index line =
    div []
        [ text
            (if index == 0 then
                "Briefing: " ++ line

             else
                line
            )
        ]


{-| One project's board: its name over the stacks it is given, side by side.
-}
board : { project : String, stacks : List (Html msg) } -> Html msg
board config =
    div [ attribute "data-piece" "board", attribute "data-state" "default" ]
        [ h2 [ attribute "data-part" "project" ] [ text config.project ]
        , div [ class "board-stacks" ] config.stacks
        ]


{-| The button that opens the report box.
-}
reportButton : { onOpen : msg } -> Html msg
reportButton config =
    button
        [ id "report-button"
        , class "report-button"
        , attribute "data-piece" "report-button"
        , attribute "data-state" "default"
        , onClick config.onOpen
        ]
        [ text "Report" ]


{-| The report box: a text area, a file input with the chosen file names, File and
Cancel, and the error when there is one. Enter without Shift submits.
-}
reportBox :
    { text : String
    , files : List String
    , error : Maybe String
    , onType : String -> msg
    , onFiles : List File -> msg
    , onSubmit : msg
    , onCancel : msg
    }
    -> Html msg
reportBox config =
    div
        [ id "report-box"
        , class "report-box"
        , attribute "data-piece" "report-box"
        , attribute "data-state" (reportBoxState config.text config.error)
        ]
        ([ textarea
            [ id "report-text"
            , attribute "data-part" "text"
            , value config.text
            , onInput config.onType
            , onPlainEnter config.onSubmit
            ]
            []
         , input
            [ id "report-files"
            , attribute "data-part" "files"
            , type_ "file"
            , multiple True
            , on "change" (Decode.map config.onFiles (Decode.at [ "target", "files" ] (Decode.list File.decoder)))
            ]
            []
         , div [] (List.map (\name -> div [] [ text name ]) config.files)
         , button [ id "report-send", attribute "data-part" "file", onClick config.onSubmit ] [ text "File" ]
         , button [ id "report-cancel", attribute "data-part" "cancel", onClick config.onCancel ] [ text "Cancel" ]
         ]
            ++ (case config.error of
                    Just error ->
                        [ div [ id "report-error", attribute "data-part" "error" ] [ text error ] ]

                    Nothing ->
                        []
               )
        )


reportBoxState : String -> Maybe String -> String
reportBoxState text_ error =
    if error /= Nothing then
        "with error"

    else if text_ /= "" then
        "with text"

    else
        "empty"


onPlainEnter : msg -> Attribute msg
onPlainEnter msg =
    preventDefaultOn "keydown"
        (Decode.map2 Tuple.pair (Decode.field "key" Decode.string) (Decode.field "shiftKey" Decode.bool)
            |> Decode.andThen
                (\( key, shift ) ->
                    if key == "Enter" && not shift then
                        Decode.succeed ( msg, True )

                    else
                        Decode.fail "not a plain Enter"
                )
        )


{-| The line that says a report was filed.
-}
notice : String -> Html msg
notice message =
    div
        [ id "report-notice"
        , class "report-notice"
        , attribute "data-piece" "notice"
        , attribute "data-state" "default"
        ]
        [ text message ]
