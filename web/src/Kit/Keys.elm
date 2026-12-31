module Kit.Keys exposing (Action(..), Row, Scope(..), Shown(..), event, keyOf, keyedOnce, keyedOutsideFields, lookup, name, neighbour, noModifiers, notRepeated, optionKeys, outsideFields, table)

{-| The one table of the keys the page takes, read by the key decoders and by
the labels that show a key. A key is named in the S- and C- form: "j", "S-d",
"C-j". Also the guards a key decoder puts on a keydown, and the step j and k
take along a list.
-}

import Json.Decode as Decode exposing (Decoder)


{-| Where a key works: anywhere on the page, on the focused card, or on the
backlog's beads.
-}
type Scope
    = Page
    | Card
    | Bead


{-| How a row's keys are drawn: every key as a keycap, or the first and last
with "to" between.
-}
type Shown
    = Each
    | Range


{-| What a key does, one constructor per meaning.
-}
type Action
    = NextCard
    | PreviousCard
    | NextStack
    | PreviousStack
    | GoBack
    | Send
    | OpenReport
    | StartSession
    | ToggleKeyList
    | Close
    | PickOption Int
    | OptionDetails Int
    | Details
    | TypeAnswer
    | Park
    | Use
    | Leave
    | NextBead
    | PreviousBead
    | Priority


{-| A row of the table; `action` is given the place of the pressed key in `keys`.
-}
type alias Row =
    { keys : List String
    , shown : Shown
    , meaning : String
    , scope : Scope
    , action : Int -> Action
    }


{-| Every key the page takes, the page's keys first, then a card's, then a
bead's.
-}
table : List Row
table =
    [ single Page "j" "next thread or briefing" NextCard
    , single Page "k" "previous thread or briefing" PreviousCard
    , single Page "l" "next stack" NextStack
    , single Page "h" "previous stack" PreviousStack
    , single Page "u" "go back" GoBack
    , single Page "S-s" "send" Send
    , single Page "~" "report" OpenReport
    , single Page "S-n" "start a session" StartSession
    , single Page "?" "keys" ToggleKeyList
    , single Page "Esc" "close" Close
    , { keys = [ "a", "b", "c", "d", "e", "f", "g" ]
      , shown = Range
      , meaning = "pick an option"
      , scope = Card
      , action = PickOption
      }
    , { keys = [ "S-a", "S-b", "S-c", "S-e", "S-f", "S-g" ]
      , shown = Each
      , meaning = "that option's details"
      , scope = Card
      , action = \place -> OptionDetails (optionOfDetailsKey place)
      }
    , single Card "S-d" "details" Details
    , single Card "t" "type an answer" TypeAnswer
    , single Card "p" "park" Park
    , single Card "Enter" "use" Use
    , single Card "Esc" "leave" Leave
    , single Bead "j" "next bead" NextBead
    , single Bead "k" "previous bead" PreviousBead
    , single Bead "p" "priority" Priority
    ]


single : Scope -> String -> String -> Action -> Row
single scope key meaning action =
    { keys = [ key ], shown = Each, meaning = meaning, scope = scope, action = \_ -> action }


{-| The option a Shift key shows the details of: d is left out, since S-d opens
all the details.
-}
optionOfDetailsKey : Int -> Int
optionOfDetailsKey place =
    if place < 3 then
        place

    else
        place + 1


{-| The action of a key in a scope; nothing when no row of the scope has it.
-}
lookup : Scope -> String -> Maybe Action
lookup scope key =
    table
        |> List.filter (\row -> row.scope == scope)
        |> List.filterMap (\row -> placeOf key row.keys |> Maybe.map row.action)
        |> List.head


placeOf : String -> List String -> Maybe Int
placeOf key keys =
    keys
        |> List.indexedMap Tuple.pair
        |> List.filter (\( _, candidate ) -> candidate == key)
        |> List.head
        |> Maybe.map Tuple.first


{-| The keys that pick an option, in the order of the options.
-}
optionKeys : List String
optionKeys =
    table
        |> List.filter (\row -> row.action 0 == PickOption 0)
        |> List.concatMap .keys


{-| The first key declared for an action; nothing when no key does it.
-}
keyOf : Action -> Maybe String
keyOf action =
    table
        |> List.filterMap
            (\row ->
                row.keys
                    |> List.indexedMap Tuple.pair
                    |> List.filter (\( place, _ ) -> row.action place == action)
                    |> List.head
                    |> Maybe.map Tuple.second
            )
        |> List.head


{-| Names a key event. The key left of 1 and a typed ~ are "~" whatever is
held; Esc and Enter are named whatever else is held; Alt gives nothing; Ctrl or Meta gives the C- prefix; a letter with Shift
is S- and the lower letter; Enter with Shift is S-Enter.
-}
name : { key : String, code : String, shift : Bool, ctrl : Bool, alt : Bool, meta : Bool } -> Maybe String
name pressed =
    if pressed.code == "Backquote" || pressed.key == "~" then
        Just "~"

    else if pressed.key == "Escape" || pressed.key == "Enter" then
        Just (shifted pressed)

    else if pressed.alt then
        Nothing

    else
        Just
            ((if pressed.ctrl || pressed.meta then
                "C-"

              else
                ""
             )
                ++ shifted pressed
            )


shifted : { a | key : String, shift : Bool } -> String
shifted pressed =
    if pressed.key == "Escape" then
        "Esc"

    else if pressed.key == "Enter" && pressed.shift then
        "S-Enter"

    else if pressed.shift && isLetter pressed.key then
        "S-" ++ String.toLower pressed.key

    else
        pressed.key


isLetter : String -> Bool
isLetter key =
    String.length key == 1 && String.toLower key /= String.toUpper key


{-| Reads a keydown event and names it; the code and the modifiers may be missing.
-}
event : Decoder (Maybe String)
event =
    Decode.map6 (\key code shift ctrl alt meta -> name { key = key, code = code, shift = shift, ctrl = ctrl, alt = alt, meta = meta })
        (Decode.field "key" Decode.string)
        (Decode.oneOf [ Decode.field "code" Decode.string, Decode.succeed "" ])
        (heldKey "shiftKey")
        (heldKey "ctrlKey")
        (heldKey "altKey")
        (heldKey "metaKey")


{-| Succeeds only when no Ctrl, Alt or Meta is held and the key is not typed in a field.
-}
keyedOutsideFields : Decoder ()
keyedOutsideFields =
    noModifiers |> Decode.andThen (\() -> outsideFields)


{-| Succeeds only on a keydown that is not an auto-repeat, outside fields and
without Ctrl, Alt or Meta, so that holding an action key acts once.
-}
keyedOnce : Decoder ()
keyedOnce =
    keyedOutsideFields |> Decode.andThen (\() -> notRepeated)


{-| Succeeds only on a keydown that is not an auto-repeat.
-}
notRepeated : Decoder ()
notRepeated =
    Decode.oneOf [ Decode.field "repeat" Decode.bool, Decode.succeed False ]
        |> Decode.andThen
            (\repeated ->
                if repeated then
                    Decode.fail "the key is held down"

                else
                    Decode.succeed ()
            )


{-| Succeeds only when no Ctrl, Alt or Meta is held.
-}
noModifiers : Decoder ()
noModifiers =
    Decode.map3 (\ctrl alt meta -> ctrl || alt || meta)
        (heldKey "ctrlKey")
        (heldKey "altKey")
        (heldKey "metaKey")
        |> Decode.andThen
            (\modified ->
                if modified then
                    Decode.fail "a modifier is held"

                else
                    Decode.succeed ()
            )


heldKey : String -> Decoder Bool
heldKey field =
    Decode.oneOf [ Decode.field field Decode.bool, Decode.succeed False ]


neighbour : a -> Int -> List a -> Maybe a
neighbour focused offset ids =
    ids
        |> List.indexedMap Tuple.pair
        |> List.filter (\( _, id ) -> id == focused)
        |> List.head
        |> Maybe.map (\( i, _ ) -> i + offset |> clamp 0 (List.length ids - 1))
        |> Maybe.andThen (\i -> List.head (List.drop i ids))


{-| Succeeds only when the key event's target is not a field being typed in:
not an input, textarea or select, and not content-editable. A checkbox is an
input nothing is typed in.
-}
outsideFields : Decoder ()
outsideFields =
    Decode.at [ "target", "tagName" ] Decode.string
        |> Decode.andThen
            (\tag ->
                Decode.map2 Tuple.pair
                    (Decode.at [ "target", "isContentEditable" ] Decode.bool)
                    (Decode.oneOf [ Decode.at [ "target", "type" ] Decode.string, Decode.succeed "" ])
                    |> Decode.andThen
                        (\( editable, kind ) ->
                            if editable || (List.member tag [ "INPUT", "TEXTAREA", "SELECT" ] && kind /= "checkbox") then
                                Decode.fail "typing in a field"

                            else
                                Decode.succeed ()
                        )
            )
