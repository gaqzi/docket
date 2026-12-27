module HeldShift exposing (Msg(..), State, decoder, encode, initial, reportStep, shiftKey, shiftKeyFor, unmarkChangedBoxes, update)

{-| The boxes Shift is held in on a phone, where Enter saves a box unless Shift
is: which they are, what a box is told of Shift and how that is saved.
-}

import Controls exposing (ShiftKey)
import Effect exposing (Effect)
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import ReportStep
import Set exposing (Set)


{-| A box is named by its key: a card's id, "report", "rename" or a message
box's key.
-}
type alias State =
    { shiftHeld : Set String -- the boxes Shift is held down in
    , shiftPressed : Set String -- and of those it was pressed in since their text changed
    }


initial : State
initial =
    { shiftHeld = Set.empty, shiftPressed = Set.empty }


type Msg
    = ShiftPressed String
    | ShiftReleased String


update : Msg -> State -> ( State, List (Effect Msg) )
update msg state =
    case msg of
        ShiftPressed box ->
            ( { state | shiftHeld = Set.insert box state.shiftHeld, shiftPressed = Set.insert box state.shiftPressed }, [] )

        ShiftReleased box ->
            ( { state | shiftHeld = Set.remove box state.shiftHeld }, [] )


reportStep : Msg -> ReportStep.Step
reportStep msg =
    case msg of
        ShiftPressed _ ->
            ReportStep.Listed "ShiftPressed"

        ShiftReleased _ ->
            ReportStep.Listed "ShiftReleased"


{-| Drops the Shift pressed in a box whose text the message changed, however it
did; textBefore and textAfter give a box's text on the page before and after it.
A mark the message brought, as a restored page's, stays.
-}
unmarkChangedBoxes : (String -> Maybe String) -> (String -> Maybe String) -> State -> State -> State
unmarkChangedBoxes textBefore textAfter before after =
    { after
        | shiftPressed =
            Set.filter
                (\box -> not (Set.member box before.shiftPressed) || textBefore box == textAfter box)
                after.shiftPressed
    }


{-| What this box is told of Shift; nothing on a computer.
-}
shiftKey : (Msg -> msg) -> Bool -> State -> String -> Maybe (ShiftKey msg)
shiftKey toMsg touch state box =
    if touch then
        Just (shiftKeyFor toMsg box { pressed = Set.member box state.shiftPressed, held = Set.member box state.shiftHeld })

    else
        Nothing


shiftKeyFor : (Msg -> msg) -> String -> { pressed : Bool, held : Bool } -> ShiftKey msg
shiftKeyFor toMsg box state =
    { pressed = state.pressed, held = state.held, onPress = toMsg (ShiftPressed box), onRelease = toMsg (ShiftReleased box) }


encode : State -> List ( String, Encode.Value )
encode state =
    encodeBoxes "shiftHeld" state.shiftHeld ++ encodeBoxes "shiftPressed" state.shiftPressed


decoder : Decoder State
decoder =
    Decode.map2 State (boxesDecoder "shiftHeld") (boxesDecoder "shiftPressed")


{-| A set of boxes; nothing when empty, as a page saved before them.
-}
encodeBoxes : String -> Set String -> List ( String, Encode.Value )
encodeBoxes key boxes =
    if Set.isEmpty boxes then
        []

    else
        [ ( key, Encode.set Encode.string boxes ) ]


boxesDecoder : String -> Decoder (Set String)
boxesDecoder key =
    Decode.oneOf [ Decode.field key (Decode.map Set.fromList (Decode.list Decode.string)), Decode.succeed Set.empty ]
