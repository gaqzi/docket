module Page.Guide.RenderedTextTest exposing (captions, suite)

import Expect
import Html.Attributes
import Page.Guide.Samples exposing (byCaption, shown)
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, containing, exactText, tag, text)
import TestQuery exposing (dataPart)


{-| The section's samples, in the order the guide draws them.
-}
captions : List String
captions =
    [ "markdown"
    ]


suite : Test
suite =
    describe "Guide.view"
        [ test "the Rendered text section is a heading of its own" <|
            \_ ->
                shown
                    |> Query.findAll [ tag "h3" ]
                    |> Query.keep (exactText "Rendered text")
                    |> Query.count (Expect.equal 1)
        , describe "the Rendered text section holds a sample of"
            (List.map holds
                [ ( "a heading", [ tag "div", class "md-heading" ] )
                , ( "emphasis", [ tag "em" ] )
                , ( "strong", [ tag "strong" ] )
                , ( "a bulleted list", [ tag "ul", containing [ tag "li" ] ] )
                , ( "a numbered list", [ tag "ol", containing [ tag "li" ] ] )
                , ( "a task list", [ tag "li", containing [ tag "input", attribute (Html.Attributes.type_ "checkbox"), attribute (Html.Attributes.disabled True) ] ] )
                , ( "a table", [ tag "table", containing [ tag "th" ], containing [ tag "td" ] ] )
                , ( "a block quote", [ tag "blockquote" ] )
                , ( "inline code", [ tag "code" ] )
                , ( "a highlighted Go code block", [ tag "pre", containing [ tag "span", class "tok-kd" ] ] )
                , ( "a web link opening in a new tab", [ tag "a", attribute (Html.Attributes.target "_blank"), attribute (Html.Attributes.rel "noopener noreferrer") ] )
                , ( "a path link", [ dataPart "path-link" ] )
                , ( "a bead id link", [ dataPart "bead-link" ] )
                ]
            )
        , test "the Rendered text section holds two code blocks, only one of them highlighted" <|
            \_ ->
                shown
                    |> byCaption "markdown"
                    |> Query.findAll [ tag "pre" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 2)
                        , Query.keep (containing [ tag "span" ]) >> Query.count (Expect.equal 1)
                        ]
        , test "raw HTML in the sample is shown as its literal text, with no b element" <|
            \_ ->
                shown
                    |> Query.find [ tag "figure", attribute (Html.Attributes.attribute "data-sample" "markdown") ]
                    |> Expect.all
                        [ Query.has [ text "<b>raw html</b> stays as written" ]
                        , Query.hasNot [ tag "b" ]
                        ]
        , test "an image in the sample is shown as its alt text and never as an img" <|
            \_ ->
                shown
                    |> Query.find [ tag "figure", attribute (Html.Attributes.attribute "data-sample" "markdown") ]
                    |> Expect.all
                        [ Query.has [ text "an image shows only its alt text: logo" ]
                        , Query.hasNot [ tag "img" ]
                        ]
        ]


holds : ( String, List Test.Html.Selector.Selector ) -> Test
holds ( name, selectors ) =
    test name <|
        \_ ->
            shown
                |> byCaption "markdown"
                |> Query.findAll selectors
                |> Query.count (Expect.atLeast 1)
