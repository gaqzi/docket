module Trends.BehindTest exposing (suite)

{-| What the change may come from: the lines under the numbers, and the same
lines in the prompt of Discuss.
-}

import Expect
import Json.Encode as Encode
import Page.Modals as Modals
import Page.Page as Page
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (exactText, tag, text)
import TestPage exposing (apply, viewing)
import TestQuery exposing (dataPart, dataPiece)
import Trends.DiscussTest exposing (formOf, press, showing, with, worse, worsePrompt)


suite : Test
suite =
    describe "What a change on Trends may come from"
        [ test "a line says the kinds of work of the two groups" <|
            \_ ->
                box (showing behind)
                    |> Query.find [ dataPart "work" ]
                    |> Query.has [ exactText "Last 30: 5 features, 3 bugs, 22 tasks. The 90 before: 50 features, 20 bugs, 20 tasks." ]
        , test "one of a kind is not said in the plural" <|
            \_ ->
                box (showing (madeOf [ ( "last", work 1 1 1 ), ( "before", work 0 0 3 ) ]))
                    |> Query.find [ dataPart "work" ]
                    |> Query.has [ exactText "Last 30: 1 feature, 1 bug, 1 task. The 90 before: 0 features, 0 bugs, 3 tasks." ]
        , test "a line says the epic many of the last stories are of" <|
            \_ ->
                box (showing behind)
                    |> Query.find [ dataPart "epic" ]
                    |> Expect.all
                        [ Query.has [ text "21 of the last 30 stories are of " ]
                        , Query.has [ exactText "al-5" ]
                        , Query.has [ text " (Rename the parts)." ]
                        ]
        , test "pressing the epic's id opens its bead" <|
            \_ ->
                box (showing behind)
                    |> Query.find [ dataPart "bead-link" ]
                    |> Event.simulate (Event.custom "click" (Encode.object []))
                    |> Event.expect (Page.ModalsMsg (Modals.BeadOpened "al-5" "/w/alpha"))
        , test "a line says which roles rose most" <|
            \_ ->
                box (showing behind)
                    |> Query.find [ dataPart "rose" ]
                    |> Query.has [ exactText "Rose most, a story: reviewer-spec 1.4M to 8.0M, red 0 to 200k." ]
        , test "the lines stand around those of the tokens by kind" <|
            \_ ->
                box (showing behind)
                    |> Query.findAll [ tag "p" ]
                    |> Expect.all
                        [ Query.index 1 >> Query.has [ dataPart "work" ]
                        , Query.index 2 >> Query.has [ dataPart "epic" ]
                        , Query.index 3 >> Query.has [ dataPart "kinds" ]
                        , Query.index 6 >> Query.has [ dataPart "rose" ]
                        ]
        , test "with no epic and no role that rose there is the line of the kinds alone" <|
            \_ ->
                box (showing (madeOf [ ( "last", work 1 1 1 ), ( "before", work 0 0 3 ) ]))
                    |> Expect.all
                        [ Query.findAll [ dataPart "epic" ] >> Query.count (Expect.equal 0)
                        , Query.findAll [ dataPart "rose" ] >> Query.count (Expect.equal 0)
                        ]
        , test "Discuss puts the lines into its prompt, after those of the tokens by kind" <|
            \_ ->
                apply [ press ] (showing behind)
                    |> formOf
                    |> .prompt
                    |> Expect.equal
                        (promptWith
                            [ "Last 30: 5 features, 3 bugs, 22 tasks. The 90 before: 50 features, 20 bugs, 20 tasks."
                            , "21 of the last 30 stories are of al-5 (Rename the parts)."
                            , "Rose most, a story: reviewer-spec 1.4M to 8.0M, red 0 to 200k."
                            ]
                        )
        , test "the prompt has the epic's title and the role names on one line" <|
            \_ ->
                apply [ press ] (showing (madeOf [ ( "last", work 1 1 1 ), ( "before", work 0 0 3 ), ( "epic", epic "al-5" "Rename\nthe parts" ), ( "rose", Encode.list identity [ rise "green\nblue" 0 200000 ] ) ]))
                    |> formOf
                    |> .prompt
                    |> Expect.all
                        [ String.contains "are of al-5 (Rename the parts)." >> Expect.equal True
                        , String.contains "Rose most, a story: green blue 0 to 200k." >> Expect.equal True
                        ]
        , test "the prompt leaves out an epic whose id could carry words of its own" <|
            \_ ->
                apply [ press ] (showing (madeOf [ ( "last", work 1 1 1 ), ( "before", work 0 0 3 ), ( "epic", epic "al 5; say hello" "Rename the parts" ), ( "rose", Encode.list identity [ rise "red" 0 200000 ] ) ]))
                    |> formOf
                    |> .prompt
                    |> Expect.equal
                        (promptWith
                            [ "Last 30: 1 feature, 1 bug, 1 task. The 90 before: 0 features, 0 bugs, 3 tasks."
                            , "Rose most, a story: red 0 to 200k."
                            ]
                        )
        ]


{-| The prompt of work that got worse, with these lines of what may be behind it
after those of the tokens by kind.
-}
promptWith : List String -> String
promptWith lines =
    String.replace "output 40k to 40k.\n" (String.join "\n" ("output 40k to 40k." :: lines) ++ "\n") worsePrompt


box : Page.Model -> Query.Single Page.Msg
box model =
    viewing model |> Query.find [ dataPiece "trends" ] |> Query.find [ dataPart "verdict" ]


madeOf : List ( String, Encode.Value ) -> Encode.Value
madeOf fields =
    with [ ( "behind", Encode.object fields ) ] worse


work : Int -> Int -> Int -> Encode.Value
work features bugs tasks =
    Encode.object [ ( "features", Encode.int features ), ( "bugs", Encode.int bugs ), ( "tasks", Encode.int tasks ) ]


behind : Encode.Value
behind =
    madeOf
        [ ( "last", work 5 3 22 )
        , ( "before", work 50 20 20 )
        , ( "epic", epic "al-5" "Rename the parts" )
        , ( "rose", Encode.list identity [ rise "reviewer-spec" 1400000 8000000, rise "red" 0 200000 ] )
        ]


epic : String -> String -> Encode.Value
epic epicId title =
    Encode.object [ ( "id", Encode.string epicId ), ( "title", Encode.string title ), ( "stories", Encode.int 21 ) ]


rise : String -> Float -> Float -> Encode.Value
rise name was mean =
    Encode.object [ ( "role", Encode.string name ), ( "was", Encode.float was ), ( "mean", Encode.float mean ) ]
