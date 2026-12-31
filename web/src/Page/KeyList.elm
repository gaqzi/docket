module Page.KeyList exposing (Msg(..), State, decoder, encode, initial, keyList, keysHint, reportStep, threadlessKeyList, update, viewKeyList)

{-| The list of the keys the page takes: whether it is open, how it is saved and
how it is drawn, and the hint that names its key.
-}

import Connection.Effect exposing (Effect)
import Html exposing (Html, button, div, h3, span, text)
import Html.Attributes exposing (attribute, class)
import Html.Events exposing (onClick)
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Kit.Controls exposing (keycap, keycapOf)
import Kit.Keys as Keys
import Kit.ReportStep as ReportStep


{-| Whether the key list is open.
-}
type alias State =
    Bool


initial : State
initial =
    False


type Msg
    = KeyListToggled
    | KeyListClosed


update : Msg -> State -> ( State, List (Effect Msg) )
update msg open =
    case msg of
        KeyListToggled ->
            ( not open, [] )

        KeyListClosed ->
            ( False, [] )


reportStep : Msg -> ReportStep.Step
reportStep msg =
    case msg of
        KeyListToggled ->
            ReportStep.Listed "KeyListToggled"

        KeyListClosed ->
            ReportStep.Listed "KeyListClosed"


{-| The saved list; it is closed in a page saved before it.
-}
decoder : Decoder State
decoder =
    Decode.oneOf [ Decode.field "keyList" Decode.bool, Decode.succeed False ]


encode : State -> List ( String, Encode.Value )
encode open =
    [ ( "keyList", Encode.bool open ) ]


{-| The list of the keys that work on the screen; an empty node while it is
closed.
-}
viewKeyList : (Msg -> msg) -> String -> State -> Html msg
viewKeyList toMsg screen open =
    if not open then
        text ""

    else if screen /= "board" then
        threadlessKeyList { onClose = toMsg KeyListClosed, beads = screen == "backlog" }

    else
        keyList { onClose = toMsg KeyListClosed }


{-| The hint beside the Report button that names the key which shows the key list.
-}
keysHint : Html msg
keysHint =
    span [ attribute "data-part" "keys-hint", class "hint" ]
        (keycapOf Keys.ToggleKeyList ++ [ text (meaningOf Keys.ToggleKeyList) ])


meaningOf : Keys.Action -> String
meaningOf action =
    Keys.table
        |> List.filter (\row -> Keys.keyOf action == List.head row.keys)
        |> List.head
        |> Maybe.map .meaning
        |> Maybe.withDefault ""


{-| The modal that lists every key the page takes, the page's keys then a card's,
with a Close button.
-}
keyList : { onClose : msg } -> Html msg
keyList config =
    keyPanel config.onClose
        [ keyGroup "On the page" (rowsIn Keys.Page)
        , keyGroup "On a thread" (rowsIn Keys.Card)
        ]


{-| The key list of a section that shows no thread: only the report, start, key
list and close keys work there, and a bead's keys where beads are listed.
-}
threadlessKeyList : { onClose : msg, beads : Bool } -> Html msg
threadlessKeyList config =
    let
        works : Keys.Row -> Bool
        works row =
            List.member (row.action 0) [ Keys.OpenReport, Keys.StartSession, Keys.ToggleKeyList, Keys.Close ]
    in
    keyPanel config.onClose
        (keyGroup "On the page" (List.filter works (rowsIn Keys.Page))
            :: (if config.beads then
                    [ keyGroup "On a bead" (rowsIn Keys.Bead) ]

                else
                    []
               )
        )


keyPanel : msg -> List (Html msg) -> Html msg
keyPanel onClose groups =
    div
        [ class "key-list"
        , attribute "data-piece" "key-list"
        , attribute "data-state" "default"
        ]
        (div [ class "key-list-head" ] [ button [ attribute "data-part" "close", onClick onClose ] [ text "Close" ] ]
            :: groups
        )


rowsIn : Keys.Scope -> List Keys.Row
rowsIn scope =
    List.filter (\row -> row.scope == scope) Keys.table


keyGroup : String -> List Keys.Row -> Html msg
keyGroup heading rows =
    div [ attribute "data-part" "group" ]
        (h3 [] [ text heading ] :: List.map keyRow rows)


keyRow : Keys.Row -> Html msg
keyRow row =
    div [ attribute "data-part" "row" ]
        (keyRowCaps row ++ [ text (" " ++ row.meaning) ])


keyRowCaps : Keys.Row -> List (Html msg)
keyRowCaps row =
    case ( row.shown, row.keys ) of
        ( Keys.Range, first :: rest ) ->
            [ keycap first
            , text "to"
            , keycap (List.foldl (\key _ -> key) first rest)
            ]

        _ ->
            row.keys
                |> List.map keycap
                |> List.intersperse (text ", ")
