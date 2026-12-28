module Page.Guide.Samples exposing (answerButton, byCaption, disabledAttribute, linesRead, sample, sampleNamed, shown)

{-| Finding and reading the style guide's samples, for the tests of its
sections.
-}

import Expect
import Html.Attributes
import Page.Guide as Guide
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, exactText, tag)
import TestQuery exposing (dataPart)


shown : Query.Single ()
shown =
    Guide.view () |> Query.fromHtml


byCaption : String -> Query.Single msg -> Query.Single msg
byCaption caption =
    Query.find [ tag "figure", sampleNamed caption ]


disabledAttribute : Test.Html.Selector.Selector
disabledAttribute =
    attribute (Html.Attributes.disabled True)


linesRead : List String -> Query.Multiple msg -> Expect.Expectation
linesRead lines =
    Expect.all
        (Query.count (Expect.equal (List.length lines))
            :: List.indexedMap (\index line -> Query.index index >> Query.has [ exactText line ]) lines
        )


sample : Int -> String -> Query.Multiple () -> Expect.Expectation
sample index name =
    Query.index index
        >> Expect.all
            [ Query.has [ attribute (Html.Attributes.attribute "data-sample" name) ]
            , Query.find [ tag "figcaption" ] >> Query.has [ exactText name ]
            ]


sampleNamed : String -> Test.Html.Selector.Selector
sampleNamed name =
    attribute (Html.Attributes.attribute "data-sample" name)


{-| Yes, then No, under the question about removing a session.
-}
answerButton : Int -> Query.Single msg -> Query.Single msg
answerButton index =
    Query.find [ dataPart "remove-question" ] >> Query.findAll [ tag "button" ] >> Query.index index
