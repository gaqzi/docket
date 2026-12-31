module Page.Guide.ColoursTest exposing (suite)

import Expect
import Html.Attributes
import Page.Guide.Samples exposing (shown)
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, exactText, style)
import TestQuery exposing (dataPart)


suite : Test
suite =
    describe "Guide.view"
        [ test "the colour list names exactly the epic's 36 variables in order" <|
            \_ ->
                shown
                    |> Query.findAll [ dataPart "palette-name" ]
                    |> Expect.all
                        (Query.count (Expect.equal 36)
                            :: List.indexedMap (\i name -> Query.index i >> Query.has [ exactText name ]) paletteNames
                        )
        , test "each swatch is painted with the variable at its position in the list" <|
            \_ ->
                shown
                    |> Query.findAll [ class "swatch" ]
                    |> Expect.all
                        (Query.count (Expect.equal 36)
                            :: List.indexedMap
                                (\i name ->
                                    Query.index i
                                        >> Query.has
                                            [ attribute (Html.Attributes.attribute "data-swatch" name)
                                            , style "background-color" ("var(" ++ name ++ ")")
                                            ]
                                )
                                paletteNames
                        )
        ]


paletteNames : List String
paletteNames =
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
    , "--trend-mark"
    , "--trend-out"
    , "--code-ground"
    , "--code-marked"
    , "--code-ink"
    , "--code-keyword"
    , "--code-string"
    , "--code-comment"
    , "--code-number"
    , "--code-function"
    , "--code-type"
    , "--code-builtin"
    , "--code-constant"
    , "--code-operator"
    ]
