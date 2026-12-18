module Guide exposing (view)

import Board
import Html exposing (Html, div, figcaption, figure, h1, h3, span, text)
import Html.Attributes exposing (attribute, class, style)
import Piece exposing (Answer(..), Place(..))


{-| The style guide: the card in each answer state, then the colour list.
Every message the cards could send is the given one, so the guide never changes the model.
-}
view : msg -> Html msg
view noop =
    div [ class "guide" ]
        [ h1 [] [ text "Style guide" ]
        , h3 [] [ text "Card" ]
        , div [ class "samples" ] (List.map (viewSample noop) samples)
        , h3 [] [ text "Colours" ]
        , div [ class "palette" ] (List.map viewSwatch palette)
        ]


type alias Sample =
    { name : String
    , answer : Answer
    , place : Place
    , detailsOpen : Bool
    }


samples : List Sample
samples =
    [ Sample "open" Open NoPlace False
    , Sample "answered, picked" (Picked "9090") NoPlace False
    , Sample "answered, typed" (Typed "7070") NoPlace False
    , Sample "parked" Parked NoPlace False
    , Sample "details closed" Open NoPlace False
    , Sample "details open" Open NoPlace True
    , Sample "focused" Open Focused False
    , Sample "typing" Open (Typing "Retry twice, then flag") False
    , Sample "start here" Open StartHere False
    ]


sampleCard : Board.Card
sampleCard =
    { id = "sample"
    , source = "story-1"
    , briefing = ""
    , question = "Which port?"
    , options = [ "8080", "9090" ]
    , recommendation = "Use 8080"
    , why = "It is free on every machine."
    , details = [ { title = "Today", body = "We use 4747." } ]
    , status = Board.Open
    , answer = ""
    }


viewSample : msg -> Sample -> Html msg
viewSample noop sample =
    figure [ attribute "data-sample" sample.name ]
        [ Piece.card
            { position = 1
            , card = sampleCard
            , answer = sample.answer
            , place = sample.place
            , details = \_ -> sample.detailsOpen
            , onPick = \_ -> noop
            , onPark = noop
            , onType = \_ -> noop
            , onUse = noop
            , onToggle = \_ _ -> noop
            }
        , figcaption [] [ text sample.name ]
        ]


viewSwatch : String -> Html msg
viewSwatch name =
    div [ class "swatch-row" ]
        [ span
            [ class "swatch"
            , attribute "data-swatch" name
            , style "background-color" ("var(" ++ name ++ ")")
            ]
            []
        , span [ attribute "data-part" "palette-name" ] [ text name ]
        ]


palette : List String
palette =
    [ "--board-ground"
    , "--card-ground"
    , "--ink"
    , "--ink-muted"
    , "--rule"
    , "--focused-ground"
    , "--focused-ink"
    , "--focused-muted"
    , "--focused-line"
    , "--typing-card-line"
    , "--typing-field-line"
    , "--field-ground"
    , "--picked-ground"
    , "--picked-ink"
    , "--answered-label"
    , "--parked-ink"
    , "--active-bar"
    , "--inactive-bar"
    , "--send-ground"
    , "--send-ink"
    , "--disabled-ink"
    , "--error-ink"
    ]
