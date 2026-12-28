module Kit.RichText exposing (Align(..), Block(..), Doc, Inline(..), Item, LinkKind(..), Token, decoder, encode, firstLine, fromText, shorten)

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


{-| The first line of a doc's first block, and the doc that follows that line.
The first line of a list or quote is that of its first item or block, and of a
code block its first line, as inline code. Nothing for an empty doc, one that
starts with a table or a rule, and one whose first line is blank.
-}
firstLine : Doc -> Maybe ( List Inline, Doc )
firstLine doc =
    splitFirstLine doc
        |> Maybe.andThen
            (\( line, rest ) ->
                if isBlank line then
                    Nothing

                else
                    Just ( line, rest )
            )


splitFirstLine : Doc -> Maybe ( List Inline, Doc )
splitFirstLine doc =
    case doc of
        [] ->
            Nothing

        block :: following ->
            splitBlock block
                |> Maybe.map (\( line, left ) -> ( line, left ++ following ))


{-| A block's first line, and what is left of the block: none or one block.
-}
splitBlock : Block -> Maybe ( List Inline, List Block )
splitBlock block =
    case block of
        Paragraph inlines ->
            Just (splitText Paragraph inlines)

        Heading level inlines ->
            Just (splitText (Heading level) inlines)

        ListBlock list ->
            splitList list

        Quote blocks ->
            splitFirstLine blocks
                |> Maybe.map (Tuple.mapSecond (wrap Quote))

        CodeBlock code ->
            Just (splitCode code)

        Table _ ->
            Nothing

        Rule ->
            Nothing


splitText : (List Inline -> Block) -> List Inline -> ( List Inline, List Block )
splitText toBlock inlines =
    case splitAtBreak inlines of
        Just ( line, after ) ->
            ( line, wrap toBlock after )

        Nothing ->
            ( inlines, [] )


{-| The inlines before and after the first break, styles and links around the
break split in two; Nothing when there is no break.
-}
splitAtBreak : List Inline -> Maybe ( List Inline, List Inline )
splitAtBreak inlines =
    walkToBreak [] inlines


{-| splitAtBreak with the inlines already passed, last first. It calls itself
in tail position, so a long first line does not exhaust the stack.
-}
walkToBreak : List Inline -> List Inline -> Maybe ( List Inline, List Inline )
walkToBreak passed inlines =
    case inlines of
        [] ->
            Nothing

        Break :: after ->
            Just ( List.reverse passed, after )

        inline :: following ->
            case splitInline inline of
                Just ( head, tail ) ->
                    Just ( List.reverse passed ++ head, tail ++ following )

                Nothing ->
                    walkToBreak (inline :: passed) following


splitInline : Inline -> Maybe ( List Inline, List Inline )
splitInline inline =
    let
        halves : (List Inline -> Inline) -> List Inline -> Maybe ( List Inline, List Inline )
        halves toInline children =
            splitAtBreak children
                |> Maybe.map (Tuple.mapBoth (wrap toInline) (wrap toInline))
    in
    case inline of
        Emphasis children ->
            halves Emphasis children

        Strong children ->
            halves Strong children

        Strike children ->
            halves Strike children

        Link kind target children ->
            halves (Link kind target) children

        Text _ ->
            Nothing

        Code _ ->
            Nothing

        Break ->
            Nothing


{-| The node around the children, or nothing when there are none.
-}
wrap : (List child -> node) -> List child -> List node
wrap toNode children =
    if List.isEmpty children then
        []

    else
        [ toNode children ]


{-| An ordered list that loses its first item starts one higher, so the items
left keep their numbers.
-}
splitList : { ordered : Bool, start : Int, items : List Item } -> Maybe ( List Inline, List Block )
splitList list =
    case list.items of
        [] ->
            Nothing

        item :: others ->
            splitFirstLine item.blocks
                |> Maybe.map
                    (\( line, left ) ->
                        if not (List.isEmpty left) then
                            ( line, [ ListBlock { list | items = { item | blocks = left } :: others } ] )

                        else if List.isEmpty others then
                            ( line, [] )

                        else if list.ordered then
                            ( line, [ ListBlock { list | start = list.start + 1, items = others } ] )

                        else
                            ( line, [ ListBlock { list | items = others } ] )
                    )


splitCode : { language : String, tokens : List Token } -> ( List Inline, List Block )
splitCode code =
    let
        ( line, after ) =
            splitTokens code.tokens
    in
    if String.trim (String.concat (List.map .text after)) == "" then
        ( [ Code line ], [] )

    else
        ( [ Code line ], [ CodeBlock { code | tokens = after } ] )


{-| The text up to the first newline, and the tokens after that newline.
-}
splitTokens : List Token -> ( String, List Token )
splitTokens tokens =
    walkToNewline [] tokens


{-| splitTokens with the texts already passed, last first. It calls itself in
tail position, so a long first line does not exhaust the stack.
-}
walkToNewline : List String -> List Token -> ( String, List Token )
walkToNewline passed tokens =
    case tokens of
        [] ->
            ( String.concat (List.reverse passed), [] )

        token :: following ->
            case String.split "\n" token.text of
                head :: next :: more ->
                    let
                        line : String
                        line =
                            String.concat (List.reverse (head :: passed))

                        left : String
                        left =
                            String.join "\n" (next :: more)
                    in
                    if left == "" then
                        ( line, following )

                    else
                        ( line, { token | text = left } :: following )

                _ ->
                    walkToNewline (token.text :: passed) following


{-| The inlines cut after so many characters of visible text, "…" following;
Nothing when they hold no more than that.
-}
shorten : Int -> List Inline -> Maybe (List Inline)
shorten limit inlines =
    if visibleLength inlines <= limit then
        Nothing

    else
        Just (takeCharacters limit inlines ++ [ Text "…" ])


visibleLength : List Inline -> Int
visibleLength inlines =
    List.sum (List.map inlineLength inlines)


inlineLength : Inline -> Int
inlineLength inline =
    case inline of
        Text text ->
            List.length (String.toList text)

        Code text ->
            List.length (String.toList text)

        Emphasis children ->
            visibleLength children

        Strong children ->
            visibleLength children

        Strike children ->
            visibleLength children

        Link _ _ children ->
            visibleLength children

        Break ->
            0


takeCharacters : Int -> List Inline -> List Inline
takeCharacters count inlines =
    walkCharacters count [] inlines


{-| takeCharacters with the inlines already taken, last first. It calls itself
in tail position, so a long first line does not exhaust the stack.
-}
walkCharacters : Int -> List Inline -> List Inline -> List Inline
walkCharacters count taken inlines =
    case inlines of
        [] ->
            List.reverse taken

        inline :: following ->
            if count <= 0 then
                List.reverse taken

            else
                walkCharacters (count - inlineLength inline) (takeFromInline count inline :: taken) following


takeFromInline : Int -> Inline -> Inline
takeFromInline count inline =
    let
        -- By code point, so that no surrogate pair is cut in two.
        start : String -> String
        start =
            String.toList >> List.take count >> String.fromList
    in
    case inline of
        Text text ->
            Text (start text)

        Code text ->
            Code (start text)

        Emphasis children ->
            Emphasis (takeCharacters count children)

        Strong children ->
            Strong (takeCharacters count children)

        Strike children ->
            Strike (takeCharacters count children)

        Link kind target children ->
            Link kind target (takeCharacters count children)

        Break ->
            Break


isBlank : List Inline -> Bool
isBlank inlines =
    List.all isBlankInline inlines


isBlankInline : Inline -> Bool
isBlankInline inline =
    case inline of
        Text text ->
            String.trim text == ""

        Code text ->
            String.trim text == ""

        Emphasis children ->
            isBlank children

        Strong children ->
            isBlank children

        Strike children ->
            isBlank children

        Link _ _ children ->
            isBlank children

        Break ->
            True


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
