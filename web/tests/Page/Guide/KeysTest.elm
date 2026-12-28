module Page.Guide.KeysTest exposing (captions, suite)

import Expect
import Page.Guide.Samples exposing (byCaption, shown)
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (class, exactText, tag)
import TestQuery exposing (dataPart, dataPiece, dataState)


{-| The section's samples, in the order the guide draws them.
-}
captions : List String
captions =
    [ "keycap"
    , "key list"
    , "key list, no threads"
    , "key list, beads"
    ]


suite : Test
suite =
    describe "Guide.view"
        [ test "the keycap sample is the keycap piece holding a" <|
            \_ ->
                shown
                    |> byCaption "keycap"
                    |> Query.find [ dataPiece "keycap" ]
                    |> Expect.all
                        [ Query.has [ dataState "default", exactText "a" ]
                        , Query.has [ class "k" ]
                        ]
        , test "the key list sample's groups are On the page, then On a thread" <|
            \_ ->
                shown
                    |> byCaption "key list"
                    |> Query.findAll [ tag "h3" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 2)
                        , Query.index 0 >> Query.has [ exactText "On the page" ]
                        , Query.index 1 >> Query.has [ exactText "On a thread" ]
                        ]
        , test "the key list sample is the key-list piece, drawn in a guide-flow wrapper" <|
            \_ ->
                shown
                    |> byCaption "key list"
                    |> Query.find [ class "guide-flow" ]
                    |> Query.has [ dataPiece "key-list" ]
        , test "the Key list section holds its three samples, and the Bead panel section follows it" <|
            \_ ->
                shown
                    |> Query.children []
                    |> Expect.all
                        [ Query.index 22 >> Query.findAll [ tag "figure" ] >> Query.count (Expect.equal 3)
                        , Query.index 23 >> Query.has [ tag "h3", exactText "Bead panel" ]
                        ]
        , describe "a threadless key list sample is the list in the flow with only the keys that work there"
            (List.map
                (\( caption, groups ) ->
                    test caption <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> Query.find [ class "guide-flow" ]
                                |> Query.find [ dataPiece "key-list" ]
                                |> Query.findAll [ dataPart "group" ]
                                |> Expect.all
                                    (Query.count (Expect.equal (List.length groups))
                                        :: List.indexedMap (\index group -> Query.index index >> groupReads group) groups
                                    )
                )
                [ ( "key list, no threads", [ onThePageWithoutThreads ] )
                , ( "key list, beads"
                  , [ onThePageWithoutThreads
                    , ( "On a bead", [ ( "j", "next bead" ), ( "k", "previous bead" ), ( "p", "priority" ) ] )
                    ]
                  )
                ]
            )
        , describe "Close on a threadless key list sample sends the guide's one message, which changes nothing"
            (List.map
                (\caption ->
                    test caption <|
                        \_ ->
                            shown
                                |> byCaption caption
                                |> Query.find [ dataPart "close" ]
                                |> Event.simulate Event.click
                                |> Event.expect ()
                )
                [ "key list, no threads", "key list, beads" ]
            )
        ]


onThePageWithoutThreads : ( String, List ( String, String ) )
onThePageWithoutThreads =
    ( "On the page", [ ( "~", "report" ), ( "?", "keys" ), ( "Esc", "close" ) ] )


{-| A key list's group: its heading, then a row for each key and its meaning.
-}
groupReads : ( String, List ( String, String ) ) -> Query.Single msg -> Expect.Expectation
groupReads ( heading, rows ) =
    Expect.all
        [ Query.find [ tag "h3" ] >> Query.has [ exactText heading ]
        , Query.findAll [ dataPart "row" ]
            >> Expect.all
                (Query.count (Expect.equal (List.length rows))
                    :: List.indexedMap
                        (\index ( key, meaning ) ->
                            Query.index index
                                >> Expect.all
                                    [ Query.find [ dataPiece "keycap" ] >> Query.has [ exactText key ]
                                    , Query.has [ exactText (" " ++ meaning) ]
                                    ]
                        )
                        rows
                )
        ]
