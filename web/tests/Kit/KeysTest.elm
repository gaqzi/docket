module Kit.KeysTest exposing (suite)

import Expect
import Json.Decode as Decode
import Json.Encode as Encode
import Kit.Keys as Keys exposing (Action(..), Scope(..), Shown(..))
import Test exposing (Test, describe, test)


suite : Test
suite =
    describe "Keys"
        [ describe "name"
            (List.map
                (\{ name, event, want } ->
                    test name <|
                        \_ ->
                            Keys.name event
                                |> Expect.equal want
                )
                [ { name = "a plain letter is itself", event = press "j", want = Just "j" }
                , { name = "a shifted capital is S- and the lower letter", event = pressWith "D" { noMods | shift = True }, want = Just "S-d" }
                , { name = "a lower letter with Shift held, as under Caps Lock, is S- and the letter", event = pressWith "d" { noMods | shift = True }, want = Just "S-d" }
                , { name = "Ctrl gives the C- prefix", event = pressWith "j" { noMods | ctrl = True }, want = Just "C-j" }
                , { name = "Meta gives the C- prefix", event = pressWith "j" { noMods | meta = True }, want = Just "C-j" }
                , { name = "Ctrl and Shift give C-S-", event = pressWith "J" { noMods | ctrl = True, shift = True }, want = Just "C-S-j" }
                , { name = "Alt gives nothing", event = pressWith "j" { noMods | alt = True }, want = Nothing }
                , { name = "? typed with Shift is ?", event = pressWith "?" { noMods | shift = True }, want = Just "?" }
                , { name = "? typed without Shift is ?", event = press "?", want = Just "?" }
                , { name = "Ctrl with ? is C-?", event = pressWith "?" { noMods | shift = True, ctrl = True }, want = Just "C-?" }
                , { name = "Alt with ? gives nothing", event = pressWith "?" { noMods | shift = True, alt = True }, want = Nothing }
                , { name = "~ is ~", event = press "~", want = Just "~" }
                , { name = "the section sign on the backquote code is ~", event = recordCode "§" "Backquote" noMods, want = Just "~" }
                , { name = "a backquote on the backquote code is ~", event = recordCode "`" "Backquote" noMods, want = Just "~" }
                , { name = "a dead key on the backquote code is ~", event = recordCode "Dead" "Backquote" noMods, want = Just "~" }
                , { name = "a dead key on the backquote code with Ctrl and Alt held is ~", event = recordCode "Dead" "Backquote" { noMods | ctrl = True, alt = True }, want = Just "~" }
                , { name = "the section sign on the backquote code with Ctrl and Alt held is ~", event = recordCode "§" "Backquote" { noMods | ctrl = True, alt = True }, want = Just "~" }
                , { name = "Escape is Esc", event = press "Escape", want = Just "Esc" }
                , { name = "Enter is Enter", event = press "Enter", want = Just "Enter" }
                , { name = "Enter with Shift is S-Enter", event = pressWith "Enter" { noMods | shift = True }, want = Just "S-Enter" }
                , { name = "Escape with Ctrl is Esc", event = pressWith "Escape" { noMods | ctrl = True }, want = Just "Esc" }
                , { name = "Escape with Meta is Esc", event = pressWith "Escape" { noMods | meta = True }, want = Just "Esc" }
                , { name = "Escape with Alt is Esc", event = pressWith "Escape" { noMods | alt = True }, want = Just "Esc" }
                , { name = "Enter with Ctrl is Enter", event = pressWith "Enter" { noMods | ctrl = True }, want = Just "Enter" }
                , { name = "Enter with Meta is Enter", event = pressWith "Enter" { noMods | meta = True }, want = Just "Enter" }
                , { name = "Enter with Alt is Enter", event = pressWith "Enter" { noMods | alt = True }, want = Just "Enter" }
                , { name = "Enter with Shift and Ctrl is S-Enter", event = pressWith "Enter" { noMods | shift = True, ctrl = True }, want = Just "S-Enter" }
                , { name = "Enter with Shift and Meta is S-Enter", event = pressWith "Enter" { noMods | shift = True, meta = True }, want = Just "S-Enter" }
                , { name = "Enter with Shift and Alt is S-Enter", event = pressWith "Enter" { noMods | shift = True, alt = True }, want = Just "S-Enter" }
                ]
            )
        , describe "lookup"
            [ describe "gives each row's action for the place of every key of the row"
                (List.concatMap
                    (\row ->
                        List.indexedMap
                            (\place key ->
                                test (scopeName row.scope ++ " " ++ key ++ " for " ++ row.meaning) <|
                                    \_ ->
                                        Keys.lookup row.scope key
                                            |> Expect.equal (Just (row.action place))
                            )
                            row.keys
                    )
                    Keys.table
                )
            , describe "gives nothing for a key that is no row's"
                (List.concatMap
                    (\key ->
                        [ test ("Page " ++ key) <|
                            \_ ->
                                Keys.lookup Page key
                                    |> Expect.equal Nothing
                        , test ("Card " ++ key) <|
                            \_ ->
                                Keys.lookup Card key
                                    |> Expect.equal Nothing
                        ]
                    )
                    [ "x", "i", "S-x", "C-j", "C-?" ]
                )
            , test "gives nothing for a card key on the page" <|
                \_ ->
                    Keys.lookup Page "a"
                        |> Expect.equal Nothing
            , test "gives nothing for a page key on a card" <|
                \_ ->
                    Keys.lookup Card "j"
                        |> Expect.equal Nothing
            , describe "spot checks"
                (List.map
                    (\{ name, scope, key, want } ->
                        test name <|
                            \_ ->
                                Keys.lookup scope key
                                    |> Expect.equal (Just want)
                    )
                    [ { name = "S-d on a card is details", scope = Card, key = "S-d", want = Details }
                    , { name = "S-e on a card is the fifth option's details", scope = Card, key = "S-e", want = OptionDetails 4 }
                    , { name = "e on a card picks the fifth option", scope = Card, key = "e", want = PickOption 4 }
                    , { name = "g on a card picks the seventh option", scope = Card, key = "g", want = PickOption 6 }
                    , { name = "Esc on the page closes", scope = Page, key = "Esc", want = Close }
                    , { name = "Esc on a card leaves", scope = Card, key = "Esc", want = Leave }
                    , { name = "S-s on the page sends", scope = Page, key = "S-s", want = Send }
                    , { name = "~ on the page opens the report", scope = Page, key = "~", want = OpenReport }
                    , { name = "? on the page toggles the key list", scope = Page, key = "?", want = ToggleKeyList }
                    , { name = "Enter on a card uses", scope = Card, key = "Enter", want = Use }
                    ]
                )
            ]
        , describe "table"
            [ test "holds the rows of the page, then of a card, then of a bead, in order" <|
                \_ ->
                    List.map (\row -> { scope = row.scope, keys = row.keys, shown = row.shown, meaning = row.meaning }) Keys.table
                        |> Expect.equal
                            [ { scope = Page, keys = [ "j" ], shown = Each, meaning = "next thread or briefing" }
                            , { scope = Page, keys = [ "k" ], shown = Each, meaning = "previous thread or briefing" }
                            , { scope = Page, keys = [ "l" ], shown = Each, meaning = "next stack" }
                            , { scope = Page, keys = [ "h" ], shown = Each, meaning = "previous stack" }
                            , { scope = Page, keys = [ "u" ], shown = Each, meaning = "go back" }
                            , { scope = Page, keys = [ "S-s" ], shown = Each, meaning = "send" }
                            , { scope = Page, keys = [ "~" ], shown = Each, meaning = "report" }
                            , { scope = Page, keys = [ "S-n" ], shown = Each, meaning = "start a session" }
                            , { scope = Page, keys = [ "?" ], shown = Each, meaning = "keys" }
                            , { scope = Page, keys = [ "Esc" ], shown = Each, meaning = "close" }
                            , { scope = Card, keys = [ "a", "b", "c", "d", "e", "f", "g" ], shown = Range, meaning = "pick an option" }
                            , { scope = Card, keys = [ "S-a", "S-b", "S-c", "S-e", "S-f", "S-g" ], shown = Each, meaning = "that option's details" }
                            , { scope = Card, keys = [ "S-d" ], shown = Each, meaning = "details" }
                            , { scope = Card, keys = [ "t" ], shown = Each, meaning = "type an answer" }
                            , { scope = Card, keys = [ "p" ], shown = Each, meaning = "park" }
                            , { scope = Card, keys = [ "Enter" ], shown = Each, meaning = "use" }
                            , { scope = Card, keys = [ "Esc" ], shown = Each, meaning = "leave" }
                            , { scope = Bead, keys = [ "j" ], shown = Each, meaning = "next bead" }
                            , { scope = Bead, keys = [ "k" ], shown = Each, meaning = "previous bead" }
                            , { scope = Bead, keys = [ "p" ], shown = Each, meaning = "priority" }
                            ]
            , test "has no row without a key" <|
                \_ ->
                    Keys.table
                        |> List.filter (\row -> List.isEmpty row.keys)
                        |> List.length
                        |> Expect.equal 0
            ]
        , describe "optionKeys"
            [ test "are the seven letters a to g" <|
                \_ ->
                    Keys.optionKeys
                        |> Expect.equal [ "a", "b", "c", "d", "e", "f", "g" ]
            , describe "each is the key of picking the option at its place"
                (List.indexedMap
                    (\place key ->
                        test ("Card " ++ key ++ " picks option " ++ String.fromInt place) <|
                            \_ ->
                                Keys.lookup Card key
                                    |> Expect.equal (Just (PickOption place))
                    )
                    Keys.optionKeys
                )
            ]
        , describe "keyOf"
            (List.map
                (\{ name, action, want } ->
                    test name <|
                        \_ ->
                            Keys.keyOf action
                                |> Expect.equal want
                )
                [ { name = "the first option is a", action = PickOption 0, want = Just "a" }
                , { name = "the seventh option is g", action = PickOption 6, want = Just "g" }
                , { name = "the fifth option's details are S-e", action = OptionDetails 4, want = Just "S-e" }
                , { name = "the fourth option's details have no key", action = OptionDetails 3, want = Nothing }
                , { name = "details are S-d", action = Details, want = Just "S-d" }
                , { name = "send is S-s", action = Send, want = Just "S-s" }
                , { name = "use is Enter", action = Use, want = Just "Enter" }
                , { name = "leave is Esc", action = Leave, want = Just "Esc" }
                , { name = "type an answer is t", action = TypeAnswer, want = Just "t" }
                , { name = "park is p", action = Park, want = Just "p" }
                , { name = "toggle the key list is ?", action = ToggleKeyList, want = Just "?" }
                ]
            )
        , describe "event"
            (List.map
                (\{ name, json, want } ->
                    test name <|
                        \_ ->
                            Decode.decodeValue Keys.event json
                                |> Expect.equal (Ok want)
                )
                [ { name = "names a key with every field given"
                  , json = pressCode "D" "KeyD" { noMods | shift = True }
                  , want = Just "S-d"
                  }
                , { name = "reads a missing code and missing modifiers as none"
                  , json = Encode.object [ ( "key", Encode.string "j" ) ]
                  , want = Just "j"
                  }
                , { name = "reads Ctrl from ctrlKey"
                  , json = Encode.object [ ( "key", Encode.string "j" ), ( "ctrlKey", Encode.bool True ) ]
                  , want = Just "C-j"
                  }
                , { name = "reads Alt from altKey"
                  , json = Encode.object [ ( "key", Encode.string "j" ), ( "altKey", Encode.bool True ) ]
                  , want = Nothing
                  }
                , { name = "reads the code of the backquote key"
                  , json = Encode.object [ ( "key", Encode.string "Dead" ), ( "code", Encode.string "Backquote" ) ]
                  , want = Just "~"
                  }
                ]
            )
        ]


type alias Mods =
    { shift : Bool, ctrl : Bool, alt : Bool, meta : Bool }


noMods : Mods
noMods =
    { shift = False, ctrl = False, alt = False, meta = False }


press : String -> { key : String, code : String, shift : Bool, ctrl : Bool, alt : Bool, meta : Bool }
press key =
    pressWith key noMods


pressWith : String -> Mods -> { key : String, code : String, shift : Bool, ctrl : Bool, alt : Bool, meta : Bool }
pressWith key mods =
    { key = key, code = "", shift = mods.shift, ctrl = mods.ctrl, alt = mods.alt, meta = mods.meta }


pressCode : String -> String -> Mods -> Encode.Value
pressCode key code mods =
    Encode.object
        [ ( "key", Encode.string key )
        , ( "code", Encode.string code )
        , ( "shiftKey", Encode.bool mods.shift )
        , ( "ctrlKey", Encode.bool mods.ctrl )
        , ( "altKey", Encode.bool mods.alt )
        , ( "metaKey", Encode.bool mods.meta )
        ]


scopeName : Scope -> String
scopeName scope =
    case scope of
        Page ->
            "Page"

        Card ->
            "Card"

        Bead ->
            "Bead"


recordCode : String -> String -> Mods -> { key : String, code : String, shift : Bool, ctrl : Bool, alt : Bool, meta : Bool }
recordCode key code mods =
    { key = key, code = code, shift = mods.shift, ctrl = mods.ctrl, alt = mods.alt, meta = mods.meta }
