module Page.KeyListTest exposing (suite)

import Expect
import Html.Attributes
import Kit.Keys as Keys
import Page.KeyList as KeyList
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, containing, exactText, tag, text)
import TestQuery exposing (dataPart)
import ViewFixtures exposing (keycapLabelled, keycapPiece)


type Msg
    = KeyListClosedMsg


suite : Test
suite =
    describe "KeyList"
        [ keyListSuite
        , keysHintSuite
        ]


keyListSuite : Test
keyListSuite =
    describe "Piece.keyList"
        [ test "it is the key-list piece in the default state" <|
            \_ ->
                keyList
                    |> Query.has
                        [ attribute (Html.Attributes.attribute "data-piece" "key-list")
                        , attribute (Html.Attributes.attribute "data-state" "default")
                        ]
        , test "it has two groups, On the page first and On a thread second, each headed by an h3" <|
            \_ ->
                keyList
                    |> Query.findAll [ dataPart "group" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 2)
                        , Query.index 0 >> Query.find [ tag "h3" ] >> Query.has [ exactText "On the page" ]
                        , Query.index 1 >> Query.find [ tag "h3" ] >> Query.has [ exactText "On a thread" ]
                        ]
        , test "the first group holds the page's rows and the second a card's, in the table's order" <|
            \_ ->
                keyList
                    |> Query.findAll [ dataPart "group" ]
                    |> Expect.all
                        [ Query.index 0 >> Query.findAll [ dataPart "row" ] >> Query.count (Expect.equal (List.length (rowsOf Keys.Page)))
                        , Query.index 1 >> Query.findAll [ dataPart "row" ] >> Query.count (Expect.equal (List.length (rowsOf Keys.Card)))
                        , Query.index 0 >> Query.findAll [ dataPart "row" ] >> Query.index 0 >> Query.has [ containing [ keycapLabelled "j" ], text "next thread or briefing" ]
                        , Query.index 0 >> Query.findAll [ dataPart "row" ] >> Query.index 8 >> Query.has [ containing [ keycapLabelled "?" ], text "keys" ]
                        , Query.index 0 >> Query.findAll [ dataPart "row" ] >> Query.index 9 >> Query.has [ containing [ keycapLabelled "Esc" ], text "close" ]
                        , Query.index 1 >> Query.findAll [ dataPart "row" ] >> Query.index 0 >> Query.has [ text "pick an option" ]
                        , Query.index 1 >> Query.findAll [ dataPart "row" ] >> Query.index 6 >> Query.has [ containing [ keycapLabelled "Esc" ], text "leave" ]
                        ]
        , test "it draws one row for every page and card row of Keys.table, so a row added to them shows with no other change" <|
            \_ ->
                keyList
                    |> Query.findAll [ dataPart "row" ]
                    |> Query.count (Expect.equal (List.length threadRows))
        , describe "each page and card row of Keys.table, in order, holds the keycaps and the meaning the table gives"
            (List.indexedMap
                (\place row ->
                    test (scopeLabel row.scope ++ " row " ++ row.meaning) <|
                        \_ ->
                            keyList
                                |> Query.findAll [ dataPart "row" ]
                                |> Query.index place
                                |> Expect.all
                                    [ Query.has [ text row.meaning ]
                                    , Query.findAll [ keycapPiece ] >> Query.count (Expect.equal (shownCount row))
                                    , Expect.all (List.indexedMap (\i label -> Query.findAll [ keycapPiece ] >> Query.index i >> Query.has [ exactText label ]) (shownKeys row))
                                    ]
                )
                threadRows
            )
        , test "the row of j reads j, then next thread or briefing" <|
            \_ ->
                rowAt 0
                    |> Expect.all
                        [ Query.findAll [ keycapPiece ] >> Query.count (Expect.equal 1)
                        , Query.has [ containing [ keycapLabelled "j" ], text "next thread or briefing" ]
                        ]
        , test "the pick row reads a to g pick an option, two keycaps with to between" <|
            \_ ->
                rowAt 10
                    |> Expect.all
                        [ Query.findAll [ keycapPiece ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ keycapPiece ] >> Query.index 0 >> Query.has [ exactText "a" ]
                        , Query.findAll [ keycapPiece ] >> Query.index 1 >> Query.has [ exactText "g" ]
                        , Query.has [ text "to", text "pick an option" ]
                        , Query.hasNot [ containing [ keycapLabelled "d" ] ]
                        ]
        , test "the option details row has six keycaps, S-a to S-g without S-d, and reads that option's details" <|
            \_ ->
                rowAt 11
                    |> Expect.all
                        [ Query.findAll [ keycapPiece ] >> Query.count (Expect.equal 6)
                        , Query.findAll [ keycapPiece ] >> Query.index 0 >> Query.has [ exactText "S-a" ]
                        , Query.findAll [ keycapPiece ] >> Query.index 1 >> Query.has [ exactText "S-b" ]
                        , Query.findAll [ keycapPiece ] >> Query.index 2 >> Query.has [ exactText "S-c" ]
                        , Query.findAll [ keycapPiece ] >> Query.index 3 >> Query.has [ exactText "S-e" ]
                        , Query.findAll [ keycapPiece ] >> Query.index 4 >> Query.has [ exactText "S-f" ]
                        , Query.findAll [ keycapPiece ] >> Query.index 5 >> Query.has [ exactText "S-g" ]
                        , Query.has [ text ",", text "that option's details" ]
                        ]
        , test "its keycaps are the keycap piece, one per key shown across the whole list" <|
            \_ ->
                keyList
                    |> Query.findAll [ keycapPiece ]
                    |> Query.count (Expect.equal (List.sum (List.map shownCount threadRows)))
        , test "its Close button reads Close and sends onClose" <|
            \_ ->
                keyList
                    |> Query.find [ dataPart "close" ]
                    |> Expect.all
                        [ Query.has [ tag "button", exactText "Close" ]
                        , Event.simulate Event.click >> Event.expect KeyListClosedMsg
                        ]
        ]


keysHintSuite : Test
keysHintSuite =
    describe "Piece.keysHint"
        [ test "it is a hint holding the keycap ? and the text keys" <|
            \_ ->
                KeyList.keysHint
                    |> Query.fromHtml
                    |> Expect.all
                        [ Query.has [ dataPart "keys-hint", class "hint" ]
                        , Query.has [ containing [ keycapLabelled "?" ] ]
                        , Query.has [ text "keys" ]
                        , Query.findAll [ keycapPiece ] >> Query.count (Expect.equal 1)
                        ]
        ]


keyList : Query.Single Msg
keyList =
    KeyList.keyList { onClose = KeyListClosedMsg }
        |> Query.fromHtml


rowAt : Int -> Query.Single Msg
rowAt place =
    keyList
        |> Query.findAll [ dataPart "row" ]
        |> Query.index place


{-| The rows the threads' key list draws: a bead's keys work on the backlog only.
-}
threadRows : List Keys.Row
threadRows =
    List.filter (\row -> row.scope /= Keys.Bead) Keys.table


rowsOf : Keys.Scope -> List Keys.Row
rowsOf scope =
    List.filter (\row -> row.scope == scope) Keys.table


shownKeys : Keys.Row -> List String
shownKeys row =
    case row.shown of
        Keys.Each ->
            row.keys

        Keys.Range ->
            List.take 1 row.keys ++ List.drop (List.length row.keys - 1) row.keys


shownCount : Keys.Row -> Int
shownCount row =
    List.length (shownKeys row)


scopeLabel : Keys.Scope -> String
scopeLabel scope =
    case scope of
        Keys.Page ->
            "page"

        Keys.Card ->
            "card"

        Keys.Bead ->
            "bead"
