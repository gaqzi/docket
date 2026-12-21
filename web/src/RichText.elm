module RichText exposing (Align(..), Block(..), Doc, Inline(..), Item, LinkKind(..), Token, decoder, encode, fromText)

{-| The tree the server renders a card's text into, and the page draws.
-}

import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode


{-| A text: its blocks, in order.
-}
type alias Doc =
    List Block


type Block
    = Paragraph (List Inline)
    | Heading Int (List Inline)
    | ListBlock { ordered : Bool, start : Int, items : List Item }
    | Quote (List Block)
    | CodeBlock { language : String, tokens : List Token }
    | Table { align : List Align, head : List (List Inline), rows : List (List (List Inline)) }
    | Rule


{-| A list item; a task item is Just its ticked state.
-}
type alias Item =
    { task : Maybe Bool
    , blocks : List Block
    }


{-| A stretch of code with the short name of its highlight class, empty for none.
-}
type alias Token =
    { class : String
    , text : String
    }


type Inline
    = Text String
    | Code String
    | Emphasis (List Inline)
    | Strong (List Inline)
    | Strike (List Inline)
    | Link LinkKind String (List Inline)
    | Break


type LinkKind
    = Web
    | Path
    | Other


type Align
    = AlignLeft
    | AlignCenter
    | AlignRight
    | AlignNone


{-| The tree of a text that is not markdown: one paragraph, a break for each
line break, every character literal.
-}
fromText : String -> Doc
fromText text =
    [ Paragraph (List.intersperse Break (List.map Text (String.lines text))) ]


{-| Reads a doc; fails on a node of a kind the page does not know.
-}
decoder : Decoder Doc
decoder =
    Decode.list blockDecoder


blockDecoder : Decoder Block
blockDecoder =
    Decode.field "kind" Decode.string
        |> Decode.andThen
            (\kind ->
                case kind of
                    "paragraph" ->
                        Decode.map Paragraph inlinesField

                    "heading" ->
                        Decode.map2 Heading (Decode.field "level" Decode.int) inlinesField

                    "list" ->
                        Decode.map3 (\ordered start items -> ListBlock { ordered = ordered, start = start, items = items })
                            (Decode.field "ordered" Decode.bool)
                            (Decode.oneOf [ Decode.field "start" Decode.int, Decode.succeed 0 ])
                            (Decode.field "items" (Decode.list itemDecoder))

                    "quote" ->
                        Decode.map Quote (Decode.field "blocks" (Decode.lazy (\_ -> decoder)))

                    "code" ->
                        Decode.map2 (\language tokens -> CodeBlock { language = language, tokens = tokens })
                            (Decode.field "language" Decode.string)
                            (Decode.field "tokens" (Decode.list tokenDecoder))

                    "table" ->
                        Decode.map3 (\align head rows -> Table { align = align, head = head, rows = rows })
                            (Decode.field "align" (Decode.list alignDecoder))
                            (Decode.field "head" (Decode.list inlinesDecoder))
                            (Decode.field "rows" (Decode.list (Decode.list inlinesDecoder)))

                    "rule" ->
                        Decode.succeed Rule

                    _ ->
                        Decode.fail ("unknown block kind " ++ kind)
            )


itemDecoder : Decoder Item
itemDecoder =
    Decode.map2 Item
        (Decode.field "task" (Decode.nullable Decode.bool))
        (Decode.field "blocks" (Decode.lazy (\_ -> decoder)))


tokenDecoder : Decoder Token
tokenDecoder =
    Decode.map2 Token
        (Decode.field "class" Decode.string)
        (Decode.field "text" Decode.string)


alignDecoder : Decoder Align
alignDecoder =
    Decode.string
        |> Decode.andThen
            (\name ->
                case name of
                    "left" ->
                        Decode.succeed AlignLeft

                    "center" ->
                        Decode.succeed AlignCenter

                    "right" ->
                        Decode.succeed AlignRight

                    "none" ->
                        Decode.succeed AlignNone

                    _ ->
                        Decode.fail ("unknown table alignment " ++ name)
            )


inlinesField : Decoder (List Inline)
inlinesField =
    Decode.field "inlines" inlinesDecoder


inlinesDecoder : Decoder (List Inline)
inlinesDecoder =
    Decode.list (Decode.lazy (\_ -> inlineDecoder))


inlineDecoder : Decoder Inline
inlineDecoder =
    Decode.field "kind" Decode.string
        |> Decode.andThen
            (\kind ->
                case kind of
                    "text" ->
                        Decode.map Text (Decode.field "text" Decode.string)

                    "code" ->
                        Decode.map Code (Decode.field "text" Decode.string)

                    "emphasis" ->
                        Decode.map Emphasis inlinesField

                    "strong" ->
                        Decode.map Strong inlinesField

                    "strike" ->
                        Decode.map Strike inlinesField

                    "link" ->
                        Decode.map3 Link
                            (Decode.field "link" linkKindDecoder)
                            (Decode.field "target" Decode.string)
                            inlinesField

                    "break" ->
                        Decode.succeed Break

                    _ ->
                        Decode.fail ("unknown inline kind " ++ kind)
            )


linkKindDecoder : Decoder LinkKind
linkKindDecoder =
    Decode.string
        |> Decode.andThen
            (\name ->
                case name of
                    "web" ->
                        Decode.succeed Web

                    "path" ->
                        Decode.succeed Path

                    "other" ->
                        Decode.succeed Other

                    _ ->
                        Decode.fail ("unknown link kind " ++ name)
            )


{-| The JSON of a doc; the inverse of decoder.
-}
encode : Doc -> Encode.Value
encode doc =
    Encode.list encodeBlock doc


encodeBlock : Block -> Encode.Value
encodeBlock block =
    case block of
        Paragraph inlines ->
            Encode.object [ ( "kind", Encode.string "paragraph" ), ( "inlines", encodeInlines inlines ) ]

        Heading level inlines ->
            Encode.object [ ( "kind", Encode.string "heading" ), ( "level", Encode.int level ), ( "inlines", encodeInlines inlines ) ]

        ListBlock list ->
            Encode.object
                [ ( "kind", Encode.string "list" )
                , ( "ordered", Encode.bool list.ordered )
                , ( "start", Encode.int list.start )
                , ( "items", Encode.list encodeItem list.items )
                ]

        Quote blocks ->
            Encode.object [ ( "kind", Encode.string "quote" ), ( "blocks", encode blocks ) ]

        CodeBlock code ->
            Encode.object
                [ ( "kind", Encode.string "code" )
                , ( "language", Encode.string code.language )
                , ( "tokens", Encode.list encodeToken code.tokens )
                ]

        Table table ->
            Encode.object
                [ ( "kind", Encode.string "table" )
                , ( "align", Encode.list (alignName >> Encode.string) table.align )
                , ( "head", Encode.list encodeInlines table.head )
                , ( "rows", Encode.list (Encode.list encodeInlines) table.rows )
                ]

        Rule ->
            Encode.object [ ( "kind", Encode.string "rule" ) ]


encodeItem : Item -> Encode.Value
encodeItem item =
    Encode.object
        [ ( "task", Maybe.map Encode.bool item.task |> Maybe.withDefault Encode.null )
        , ( "blocks", encode item.blocks )
        ]


encodeToken : Token -> Encode.Value
encodeToken token =
    Encode.object [ ( "class", Encode.string token.class ), ( "text", Encode.string token.text ) ]


alignName : Align -> String
alignName align =
    case align of
        AlignLeft ->
            "left"

        AlignCenter ->
            "center"

        AlignRight ->
            "right"

        AlignNone ->
            "none"


encodeInlines : List Inline -> Encode.Value
encodeInlines inlines =
    Encode.list encodeInline inlines


encodeInline : Inline -> Encode.Value
encodeInline inline =
    case inline of
        Text text ->
            Encode.object [ ( "kind", Encode.string "text" ), ( "text", Encode.string text ) ]

        Code text ->
            Encode.object [ ( "kind", Encode.string "code" ), ( "text", Encode.string text ) ]

        Emphasis inlines ->
            Encode.object [ ( "kind", Encode.string "emphasis" ), ( "inlines", encodeInlines inlines ) ]

        Strong inlines ->
            Encode.object [ ( "kind", Encode.string "strong" ), ( "inlines", encodeInlines inlines ) ]

        Strike inlines ->
            Encode.object [ ( "kind", Encode.string "strike" ), ( "inlines", encodeInlines inlines ) ]

        Link kind target inlines ->
            Encode.object
                [ ( "kind", Encode.string "link" )
                , ( "link", Encode.string (linkKindName kind) )
                , ( "target", Encode.string target )
                , ( "inlines", encodeInlines inlines )
                ]

        Break ->
            Encode.object [ ( "kind", Encode.string "break" ) ]


linkKindName : LinkKind -> String
linkKindName kind =
    case kind of
        Web ->
            "web"

        Path ->
            "path"

        Other ->
            "other"
