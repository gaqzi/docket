module Piece exposing (Answer(..), Place(..), card)

import Board
import Html exposing (Attribute, Html, article, button, details, div, input, span, summary, text)
import Html.Attributes exposing (attribute, class, placeholder, value)
import Html.Events exposing (on, onClick, onInput)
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
-}
card :
    { position : Int
    , card : Board.Card
    , answer : Answer
    , place : Place
    , details : String -> Bool
    , onPick : String -> msg
    , onPark : msg
    , onType : String -> msg
    , onUse : msg
    , onToggle : String -> Bool -> msg
    }
    -> Html msg
card config =
    article
        [ class "card"
        , attribute "data-piece" "card"
        , attribute "data-state" (stateName config.answer)
        , attribute "data-place" (placeName config.place)
        ]
        [ span [ class "position" ] [ text (String.fromInt config.position) ]
        , div []
            ([ viewHeading config.answer config.place config.card.question
             , div [ class "why" ] [ text config.card.recommendation ]
             , div [ class "why" ] [ text config.card.why ]
             , div [ class "options" ] (List.indexedMap (viewOption config.answer config.onPick) config.card.options)
             ]
                ++ viewTyped config.answer
                ++ [ div [ class "actions" ]
                        [ button [ onClick config.onPark ] [ text "park" ]
                        , input (placeholder "Or type an answer" :: onInput config.onType :: typingValue config.place) []
                        , button [ onClick config.onUse ] [ text "Use" ]
                        ]
                   ]
                ++ List.map (viewDetail config.details config.onToggle) config.card.details
            )
        ]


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


typingValue : Place -> List (Attribute msg)
typingValue place =
    case place of
        Typing typed ->
            [ value typed ]

        _ ->
            []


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


viewOption : Answer -> (String -> msg) -> Int -> String -> Html msg
viewOption answer onPick index option =
    let
        label =
            if index == 0 then
                option ++ " (suggested)"

            else
                option
    in
    case answer of
        Picked picked ->
            if option == picked then
                button [ class "option option-picked", onClick (onPick option) ] [ text (label ++ " ✓") ]

            else
                button [ class "option option-dimmed", onClick (onPick option) ] [ text label ]

        _ ->
            button [ class "option", onClick (onPick option) ] [ text label ]


viewTyped : Answer -> List (Html msg)
viewTyped answer =
    case answer of
        Typed typed ->
            [ div [ class "chip-typed" ] [ span [ class "chip-name" ] [ text "Typed" ], text (typed ++ " ✓") ] ]

        _ ->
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
