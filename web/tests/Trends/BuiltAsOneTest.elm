module Trends.BuiltAsOneTest exposing (suite)

{-| The epics that were built as one, listed under the charts.
-}

import Expect
import Json.Encode as Encode
import Page.Modals as Modals
import Page.Page as Page
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (exactText, text)
import TestPage exposing (viewing)
import TestQuery exposing (dataPart, dataPiece)
import Trends.DiscussTest exposing (showing, with, worse)


suite : Test
suite =
    describe "Trends epics built as one"
        [ test "a line says the epic's id, title, working time and tokens" <|
            \_ ->
                list (showing (shop [ read ]))
                    |> Expect.all
                        [ Query.has [ text "Built as one: " ]
                        , Query.has [ exactText "al-20" ]
                        , Query.has [ text " (Read the log), 16 h, 330M tokens" ]
                        ]
        , test "each epic has its line, in docket's order" <|
            \_ ->
                list (showing (shop [ read, epic "al-30" "Count" 5 1000 ]))
                    |> Query.findAll [ dataPart "built" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 2)
                        , Query.index 0 >> Query.has [ exactText "al-20" ]
                        , Query.index 1 >> Query.has [ text " (Count), 5 min, 1k tokens" ]
                        ]
        , test "stands last, under the charts" <|
            \_ ->
                section (showing (shop [ read ]))
                    |> Query.children []
                    |> Query.index -1
                    |> Query.has [ dataPart "built-as-one" ]
        , test "is not there with none" <|
            \_ ->
                section (showing (shop []))
                    |> Query.findAll [ dataPart "built-as-one" ]
                    |> Query.count (Expect.equal 0)
        , test "pressing an epic's id opens its bead" <|
            \_ ->
                list (showing (shop [ read ]))
                    |> Query.find [ dataPart "bead-link" ]
                    |> Event.simulate (Event.custom "click" (Encode.object []))
                    |> Event.expect (Page.ModalsMsg (Modals.BeadOpened "al-20" "/w/alpha"))
        ]


section : Page.Model -> Query.Single Page.Msg
section model =
    viewing model |> Query.find [ dataPiece "trends" ]


list : Page.Model -> Query.Single Page.Msg
list model =
    section model |> Query.find [ dataPart "built-as-one" ]


shop : List Encode.Value -> Encode.Value
shop epics =
    with [ ( "builtAsOne", Encode.list identity epics ) ] worse


epic : String -> String -> Int -> Int -> Encode.Value
epic id title minutes tokens =
    Encode.object
        [ ( "id", Encode.string id )
        , ( "title", Encode.string title )
        , ( "workingMinutes", Encode.int minutes )
        , ( "tokens", Encode.int tokens )
        ]


read : Encode.Value
read =
    epic "al-20" "Read the log" 962 330000000
