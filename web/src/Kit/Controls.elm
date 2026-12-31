module Kit.Controls exposing (ShiftKey, boolText, cannotStartSentence, ifElse, keycap, keycapIf, keycapOf, onEnterOrEsc, onPlainEnter, openAttributes, plainClick, toggledOpen, unsentLabel, viewHint)

{-| Keycaps, folds, the keys of a text box and the like, which many components
of the page draw with.
-}

import Html exposing (Attribute, Html, span, text)
import Html.Attributes exposing (attribute, class)
import Html.Events exposing (custom, on, stopPropagationOn)
import Json.Decode as Decode exposing (Decoder)
import Kit.Keys as Keys


{-| What a text box is told of the Shift key on a phone: whether it was pressed
since the box's text last changed, whether it is held down, and what to send when
it goes down and when it is let go.
-}
type alias ShiftKey msg =
    { pressed : Bool
    , held : Bool
    , onPress : msg
    , onRelease : msg
    }


unsentLabel : Bool -> String
unsentLabel sending =
    if sending then
        "Sending"

    else
        "Not sent yet"


{-| Why docket starts no session for a project: folder is the one a project has
to be in.
-}
cannotStartSentence : String -> String
cannotStartSentence folder =
    "docket can start sessions only in a directory in " ++ folder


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


keycapIf : Bool -> Keys.Action -> List (Html msg)
keycapIf shown action =
    if shown then
        keycapOf action

    else
        []


{-| The keycap of the key that does the action; none when no key does.
-}
keycapOf : Keys.Action -> List (Html msg)
keycapOf action =
    Keys.keyOf action |> Maybe.map (\key -> [ keycap key ]) |> Maybe.withDefault []


viewHint : Keys.Action -> String -> Html msg
viewHint action meaning =
    span [ attribute "data-part" "hint", class "hint" ] (keycapOf action ++ [ text meaning ])


openAttributes : Bool -> List (Attribute msg)
openAttributes open =
    if open then
        [ attribute "open" "" ]

    else
        []


{-| Whether the details a toggle event comes from is now open.
-}
toggledOpen : Decoder Bool
toggledOpen =
    Decode.at [ "target", "open" ] Decode.bool


{-| The message of a click with the main button and no modifier held, which
keeps the browser from following the link; fails for any other click.
-}
plainClick : msg -> Decode.Decoder ( msg, Bool )
plainClick msg =
    Decode.map5 (\button ctrl meta shift alt -> button == 0 && not (ctrl || meta || shift || alt))
        (Decode.field "button" Decode.int)
        (Decode.field "ctrlKey" Decode.bool)
        (Decode.field "metaKey" Decode.bool)
        (Decode.field "shiftKey" Decode.bool)
        (Decode.field "altKey" Decode.bool)
        |> Decode.andThen
            (\plain ->
                if plain then
                    Decode.succeed ( msg, True )

                else
                    Decode.fail "the browser takes this click"
            )


{-| Saves with Enter in a text box, leaving any other Enter to the browser, which
makes a new line. On a computer the event's Shift says which. A phone's keyboard
turns Shift on by itself, so there the event's Shift says nothing: Enter saves
unless Shift is held down or was pressed since the text last changed.
-}
onPlainEnter : Maybe (ShiftKey msg) -> msg -> List (Attribute msg)
onPlainEnter shift save =
    custom "keydown" (Keys.event |> Decode.andThen (textKeydown shift save))
        :: (Maybe.map onShiftLetGo shift |> Maybe.withDefault [])


{-| onPlainEnter, with Esc cancelling and going no further.
-}
onEnterOrEsc : Maybe (ShiftKey msg) -> msg -> msg -> List (Attribute msg)
onEnterOrEsc shift save cancel =
    let
        keydown : Maybe String -> Decode.Decoder { message : msg, stopPropagation : Bool, preventDefault : Bool }
        keydown named =
            if named == Keys.keyOf Keys.Close then
                Decode.succeed { message = cancel, stopPropagation = True, preventDefault = True }

            else
                textKeydown shift save named
    in
    custom "keydown" (Keys.event |> Decode.andThen keydown)
        :: (Maybe.map onShiftLetGo shift |> Maybe.withDefault [])


textKeydown : Maybe (ShiftKey msg) -> msg -> Maybe String -> Decode.Decoder { message : msg, stopPropagation : Bool, preventDefault : Bool }
textKeydown shift save named =
    let
        saved : Decode.Decoder { message : msg, stopPropagation : Bool, preventDefault : Bool }
        saved =
            Decode.succeed { message = save, stopPropagation = False, preventDefault = True }
    in
    case shift of
        Just key ->
            if named == Just "Shift" then
                -- Shift stops going down here and coming up in onShiftLetGo: Elm
                -- redraws at once only for an event that stops, so a fast Enter
                -- after either finds the box told of the Shift.
                Decode.succeed { message = key.onPress, stopPropagation = True, preventDefault = False }

            else if savesOnPhone key named then
                saved

            else
                Decode.fail "not an Enter that saves"

        Nothing ->
            if named == Keys.keyOf Keys.Use then
                saved

            else
                Decode.fail "not a plain Enter"


savesOnPhone : ShiftKey msg -> Maybe String -> Bool
savesOnPhone key named =
    not key.held
        && not key.pressed
        && (named == Keys.keyOf Keys.Use || named == Just "S-Enter")


{-| Tells of Shift let go: by its keyup, or by the box losing focus while it is
held, after which no keyup reaches the box.
-}
onShiftLetGo : ShiftKey msg -> List (Attribute msg)
onShiftLetGo key =
    [ stopPropagationOn "keyup"
        (Decode.field "key" Decode.string
            |> Decode.andThen
                (\name ->
                    if name == "Shift" then
                        Decode.succeed ( key.onRelease, True )

                    else
                        Decode.fail "not Shift"
                )
        )
    , on "focusout"
        (if key.held then
            Decode.succeed key.onRelease

         else
            Decode.fail "Shift is not held"
        )
    ]


boolText : Bool -> String
boolText flag =
    ifElse flag "true" "false"


ifElse : Bool -> a -> a -> a
ifElse flag yes no =
    if flag then
        yes

    else
        no
