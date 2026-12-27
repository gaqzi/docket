module TestQuery exposing (Child(..), childrenAre, countReads, dataPart, dataPiece, dataPlace, dataState, openAttribute)

{-| Finding and reading what the page draws, by the names in its markup.
-}

import Expect
import Html.Attributes
import Test.Html.Query as Query
import Test.Html.Selector exposing (Selector, attribute, exactText)


dataPart : String -> Selector
dataPart name =
    attribute (Html.Attributes.attribute "data-part" name)


dataPiece : String -> Selector
dataPiece name =
    attribute (Html.Attributes.attribute "data-piece" name)


dataState : String -> Selector
dataState name =
    attribute (Html.Attributes.attribute "data-state" name)


dataPlace : String -> Selector
dataPlace name =
    attribute (Html.Attributes.attribute "data-place" name)


openAttribute : Selector
openAttribute =
    attribute (Html.Attributes.attribute "open" "")


{-| A stack's count part: its figure, then its label "answered".
-}
countReads : String -> Query.Single msg -> Expect.Expectation
countReads figure =
    Query.children []
        >> Expect.all
            [ Query.index 0 >> Query.has [ dataPart "figure", exactText figure ]
            , Query.index 1 >> Query.has [ dataPart "label", exactText "answered" ]
            ]


{-| What one child of a list on the page is: the empty text node of a slot
that holds nothing, or a node the selector finds something in.
-}
type Child
    = Empty
    | Holds Selector


childrenAre : List Child -> Query.Single msg -> Expect.Expectation
childrenAre want =
    Query.children []
        >> Expect.all
            (Query.count (Expect.equal (List.length want))
                :: List.indexedMap (\index child -> Query.index index >> childIs child) want
            )


childIs : Child -> Query.Single msg -> Expect.Expectation
childIs child =
    case child of
        Empty ->
            Expect.all
                [ Query.has [ exactText "" ]
                , Query.children [] >> Query.count (Expect.equal 0)
                ]

        Holds selector ->
            Query.has [ selector ]
