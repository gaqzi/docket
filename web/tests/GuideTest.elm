module GuideTest exposing (suite)

import Expect
import Guide
import Html.Attributes
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, containing, exactText, style, tag, text)


suite : Test
suite =
    describe "Guide.view"
        [ test "the sample cards are drawn in order, each in a figure named for its caption" <|
            \_ ->
                shown
                    |> Query.findAll [ tag "figure" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 6)
                        , sample 0 "open"
                        , sample 1 "answered, picked"
                        , sample 2 "answered, typed"
                        , sample 3 "parked"
                        , sample 4 "details closed"
                        , sample 5 "details open"
                        ]
        , test "each figure holds the card piece in the state its caption names" <|
            \_ ->
                shown
                    |> Query.findAll [ tag "figure" ]
                    |> Expect.all
                        [ Query.index 0 >> Query.has [ state "open" ]
                        , Query.index 1 >> Query.has [ state "answered, picked" ]
                        , Query.index 2 >> Query.has [ state "answered, typed" ]
                        , Query.index 3 >> Query.has [ state "parked" ]
                        ]
        , test "the details closed and details open samples are open cards with no place" <|
            \_ ->
                shown
                    |> Query.findAll [ tag "figure" ]
                    |> Expect.all
                        [ Query.index 4
                            >> Expect.all
                                [ Query.has [ state "open", attribute (Html.Attributes.attribute "data-place" "none") ]
                                , Query.find [ tag "details" ] >> Query.hasNot [ openAttribute ]
                                ]
                        , Query.index 5
                            >> Expect.all
                                [ Query.has [ state "open", attribute (Html.Attributes.attribute "data-place" "none") ]
                                , Query.find [ tag "details" ] >> Query.has [ openAttribute ]
                                ]
                        ]
        , test "the colour list names exactly the epic's 22 variables in order" <|
            \_ ->
                shown
                    |> Query.findAll [ part "palette-name" ]
                    |> Expect.all
                        (Query.count (Expect.equal 22)
                            :: List.indexedMap (\i name -> Query.index i >> Query.has [ exactText name ]) paletteNames
                        )
        , test "each swatch is painted with the variable at its position in the list" <|
            \_ ->
                shown
                    |> Query.findAll [ class "swatch" ]
                    |> Expect.all
                        (Query.count (Expect.equal 22)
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


shown : Query.Single ()
shown =
    Guide.view () |> Query.fromHtml


sample : Int -> String -> Query.Multiple () -> Expect.Expectation
sample index name =
    Query.index index
        >> Expect.all
            [ Query.has [ attribute (Html.Attributes.attribute "data-sample" name) ]
            , Query.find [ tag "figcaption" ] >> Query.has [ exactText name ]
            ]


state : String -> Test.Html.Selector.Selector
state name =
    attribute (Html.Attributes.attribute "data-state" name)


openAttribute : Test.Html.Selector.Selector
openAttribute =
    attribute (Html.Attributes.attribute "open" "")


part : String -> Test.Html.Selector.Selector
part name =
    attribute (Html.Attributes.attribute "data-part" name)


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
    ]
