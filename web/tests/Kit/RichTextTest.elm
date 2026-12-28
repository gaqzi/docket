module Kit.RichTextTest exposing (suite)

import Expect
import Json.Decode as Decode
import Kit.RichText as RichText exposing (Align(..), Block(..), Inline(..), LinkKind(..))
import Test exposing (Test, describe, test)


suite : Test
suite =
    describe "RichText"
        [ decoderSuite
        , encodeSuite
        , fromTextSuite
        , firstLineSuite
        ]


firstLineSuite : Test
firstLineSuite =
    describe "firstLine"
        [ describe "takes the first line and leaves what follows"
            (List.map splits
                [ ( "a paragraph with no break is taken whole"
                  , [ Paragraph [ Text "a ", Code "b" ] ]
                  , ( [ Text "a ", Code "b" ], [] )
                  )
                , ( "a paragraph is taken up to its first break"
                  , [ Paragraph [ Text "a", Break, Text "b", Break, Text "c" ] ]
                  , ( [ Text "a" ], [ Paragraph [ Text "b", Break, Text "c" ] ] )
                  )
                , ( "the blocks after the first paragraph stay"
                  , [ Paragraph [ Text "a" ], Paragraph [ Text "b" ] ]
                  , ( [ Text "a" ], [ Paragraph [ Text "b" ] ] )
                  )
                , ( "a heading gives its text"
                  , [ Heading 2 [ Text "h" ], Paragraph [ Text "b" ] ]
                  , ( [ Text "h" ], [ Paragraph [ Text "b" ] ] )
                  )
                , ( "a list gives its first item's line, the emptied item dropped"
                  , [ bullets [ [ Paragraph [ Text "a" ] ], [ Paragraph [ Text "b" ] ] ] ]
                  , ( [ Text "a" ], [ bullets [ [ Paragraph [ Text "b" ] ] ] ] )
                  )
                , ( "a list item keeps what follows its first line"
                  , [ bullets [ [ Paragraph [ Text "a", Break, Text "b" ] ] ] ]
                  , ( [ Text "a" ], [ bullets [ [ Paragraph [ Text "b" ] ] ] ] )
                  )
                , ( "a list item keeps its later paragraph"
                  , [ bullets [ [ Paragraph [ Text "a" ], Paragraph [ Text "b" ] ] ] ]
                  , ( [ Text "a" ], [ bullets [ [ Paragraph [ Text "b" ] ] ] ] )
                  )
                , ( "a numbered list that loses its first item starts one higher, so the next keeps its number"
                  , [ numberedFrom 3 [ [ Paragraph [ Text "a" ] ], [ Paragraph [ Text "b" ] ] ] ]
                  , ( [ Text "a" ], [ numberedFrom 4 [ [ Paragraph [ Text "b" ] ] ] ] )
                  )
                , ( "a numbered list that keeps its first item keeps its start"
                  , [ numberedFrom 3 [ [ Paragraph [ Text "a", Break, Text "b" ] ] ] ]
                  , ( [ Text "a" ], [ numberedFrom 3 [ [ Paragraph [ Text "b" ] ] ] ] )
                  )
                , ( "a list of one line leaves nothing"
                  , [ bullets [ [ Paragraph [ Text "a" ] ] ] ]
                  , ( [ Text "a" ], [] )
                  )
                , ( "a quote gives its first paragraph's line"
                  , [ Quote [ Paragraph [ Text "a", Break, Text "b" ] ] ]
                  , ( [ Text "a" ], [ Quote [ Paragraph [ Text "b" ] ] ] )
                  )
                , ( "a quote of one line leaves nothing"
                  , [ Quote [ Paragraph [ Text "a" ] ], Rule ]
                  , ( [ Text "a" ], [ Rule ] )
                  )
                , ( "a list inside a quote gives its first item's line"
                  , [ Quote [ bullets [ [ Paragraph [ Text "a" ] ] ] ] ]
                  , ( [ Text "a" ], [] )
                  )
                , ( "a code block gives its first line as code"
                  , [ codeBlock [ { class = "", text = "x := 1\ny := 2" } ] ]
                  , ( [ Code "x := 1" ], [ codeBlock [ { class = "", text = "y := 2" } ] ] )
                  )
                , ( "a code block's first line joins its tokens"
                  , [ codeBlock [ { class = "kd", text = "func" }, { class = "", text = " main\n}" } ] ]
                  , ( [ Code "func main" ], [ codeBlock [ { class = "", text = "}" } ] ] )
                  )
                , ( "a code block of one line leaves nothing"
                  , [ codeBlock [ { class = "", text = "go test" } ] ]
                  , ( [ Code "go test" ], [] )
                  )
                , ( "a break inside emphasis splits it"
                  , [ Paragraph [ Emphasis [ Text "a", Break, Text "b" ] ] ]
                  , ( [ Emphasis [ Text "a" ] ], [ Paragraph [ Emphasis [ Text "b" ] ] ] )
                  )
                , ( "a break inside strong splits it and keeps the text around it"
                  , [ Paragraph [ Text "x ", Strong [ Text "a", Break, Text "b" ], Text " y" ] ]
                  , ( [ Text "x ", Strong [ Text "a" ] ], [ Paragraph [ Strong [ Text "b" ], Text " y" ] ] )
                  )
                , ( "a break inside a link splits it, both halves to the same target"
                  , [ Paragraph [ Link Web "https://example.com" [ Text "a", Break, Text "b" ] ] ]
                  , ( [ Link Web "https://example.com" [ Text "a" ] ], [ Paragraph [ Link Web "https://example.com" [ Text "b" ] ] ] )
                  )
                ]
            )
        , describe "takes a first line of very many parts without running out of stack"
            (List.map splits
                [ ( "many inlines before a break"
                  , [ Paragraph (manyTexts ++ [ Break, Text "b" ]) ]
                  , ( manyTexts, [ Paragraph [ Text "b" ] ] )
                  )
                , ( "many inlines and no break"
                  , [ Paragraph manyTexts ]
                  , ( manyTexts, [] )
                  )
                , ( "many inlines inside emphasis before its break"
                  , [ Paragraph [ Emphasis (manyTexts ++ [ Break, Text "b" ]) ] ]
                  , ( [ Emphasis manyTexts ], [ Paragraph [ Emphasis [ Text "b" ] ] ] )
                  )
                , ( "many inlines inside a link before its break"
                  , [ Paragraph [ Link Web "https://example.com" (manyTexts ++ [ Break, Text "b" ]) ] ]
                  , ( [ Link Web "https://example.com" manyTexts ], [ Paragraph [ Link Web "https://example.com" [ Text "b" ] ] ] )
                  )
                , ( "a code block of one line of many tokens"
                  , [ codeBlock (List.repeat many { class = "", text = "a " }) ]
                  , ( [ Code (String.repeat many "a ") ], [] )
                  )
                ]
            )
        , describe "gives none"
            (List.map givesNone
                [ ( "an empty doc", [] )
                , ( "a doc that starts with a table", [ Table { align = [], head = [], rows = [] }, Paragraph [ Text "a" ] ] )
                , ( "a doc that starts with a rule", [ Rule, Paragraph [ Text "a" ] ] )
                ]
            )
        ]


{-| More inlines or tokens than a briefing of 20,000 bytes holds.
-}
many : Int
many =
    10000


manyTexts : List Inline
manyTexts =
    List.repeat many (Text "a")


splits : ( String, RichText.Doc, ( List Inline, RichText.Doc ) ) -> Test
splits ( name, doc, want ) =
    test name <|
        \_ ->
            RichText.firstLine doc
                |> Expect.equal (Just want)


givesNone : ( String, RichText.Doc ) -> Test
givesNone ( name, doc ) =
    test name <|
        \_ ->
            RichText.firstLine doc
                |> Expect.equal Nothing


bullets : List (List RichText.Block) -> RichText.Block
bullets items =
    ListBlock { ordered = False, start = 0, items = List.map plainItem items }


numberedFrom : Int -> List (List RichText.Block) -> RichText.Block
numberedFrom start items =
    ListBlock { ordered = True, start = start, items = List.map plainItem items }


plainItem : List RichText.Block -> RichText.Item
plainItem blocks =
    { task = Nothing, blocks = blocks }


codeBlock : List RichText.Token -> RichText.Block
codeBlock tokens =
    CodeBlock { language = "go", tokens = tokens }


decoderSuite : Test
decoderSuite =
    describe "decoder"
        [ describe "a block kind"
            (List.map decodes
                [ ( "paragraph"
                  , """[{"kind":"paragraph","inlines":[{"kind":"text","text":"hello"}]}]"""
                  , [ Paragraph [ Text "hello" ] ]
                  )
                , ( "heading with its level"
                  , """[{"kind":"heading","level":3,"inlines":[{"kind":"text","text":"Title"}]}]"""
                  , [ Heading 3 [ Text "Title" ] ]
                  )
                , ( "bullet list without a start and with a task item of each state"
                  , """[{"kind":"list","ordered":false,"items":[{"task":null,"blocks":[{"kind":"paragraph","inlines":[{"kind":"text","text":"a"}]}]},{"task":true,"blocks":[{"kind":"paragraph","inlines":[{"kind":"text","text":"b"}]}]},{"task":false,"blocks":[{"kind":"paragraph","inlines":[{"kind":"text","text":"c"}]}]}]}]"""
                  , [ ListBlock
                        { ordered = False
                        , start = 0
                        , items =
                            [ { task = Nothing, blocks = [ Paragraph [ Text "a" ] ] }
                            , { task = Just True, blocks = [ Paragraph [ Text "b" ] ] }
                            , { task = Just False, blocks = [ Paragraph [ Text "c" ] ] }
                            ]
                        }
                    ]
                  )
                , ( "bullet list with start 0"
                  , """[{"kind":"list","ordered":false,"start":0,"items":[{"task":null,"blocks":[]}]}]"""
                  , [ ListBlock { ordered = False, start = 0, items = [ { task = Nothing, blocks = [] } ] } ]
                  )
                , ( "numbered list with its start"
                  , """[{"kind":"list","ordered":true,"start":3,"items":[{"task":null,"blocks":[{"kind":"paragraph","inlines":[{"kind":"text","text":"x"}]}]}]}]"""
                  , [ ListBlock { ordered = True, start = 3, items = [ { task = Nothing, blocks = [ Paragraph [ Text "x" ] ] } ] } ]
                  )
                , ( "quote of blocks"
                  , """[{"kind":"quote","blocks":[{"kind":"paragraph","inlines":[{"kind":"text","text":"q"}]}]}]"""
                  , [ Quote [ Paragraph [ Text "q" ] ] ]
                  )
                , ( "code block with its language and tokens"
                  , """[{"kind":"code","language":"go","tokens":[{"class":"kd","text":"func"},{"class":"","text":" main"}]}]"""
                  , [ CodeBlock { language = "go", tokens = [ { class = "kd", text = "func" }, { class = "", text = " main" } ] } ]
                  )
                , ( "table with every alignment"
                  , """[{"kind":"table","align":["left","center","right","none"],"head":[[{"kind":"text","text":"a"}],[{"kind":"text","text":"b"}],[{"kind":"text","text":"c"}],[{"kind":"text","text":"d"}]],"rows":[[[{"kind":"text","text":"1"}],[],[],[{"kind":"code","text":"4"}]]]}]"""
                  , [ Table
                        { align = [ AlignLeft, AlignCenter, AlignRight, AlignNone ]
                        , head = [ [ Text "a" ], [ Text "b" ], [ Text "c" ], [ Text "d" ] ]
                        , rows = [ [ [ Text "1" ], [], [], [ Code "4" ] ] ]
                        }
                    ]
                  )
                , ( "rule", """[{"kind":"rule"}]""", [ Rule ] )
                , ( "an empty doc", "[]", [] )
                ]
            )
        , describe "an inline kind"
            (List.map decodesInline
                [ ( "text", """{"kind":"text","text":"a b"}""", Text "a b" )
                , ( "code", """{"kind":"code","text":"go.mod"}""", Code "go.mod" )
                , ( "emphasis", """{"kind":"emphasis","inlines":[{"kind":"text","text":"e"}]}""", Emphasis [ Text "e" ] )
                , ( "strong", """{"kind":"strong","inlines":[{"kind":"text","text":"s"}]}""", Strong [ Text "s" ] )
                , ( "strike", """{"kind":"strike","inlines":[{"kind":"text","text":"x"}]}""", Strike [ Text "x" ] )
                , ( "break", """{"kind":"break"}""", Break )
                , ( "web link", """{"kind":"link","link":"web","target":"https://example.com","inlines":[{"kind":"text","text":"site"}]}""", Link Web "https://example.com" [ Text "site" ] )
                , ( "path link", """{"kind":"link","link":"path","target":"internal/board/board.go","inlines":[{"kind":"text","text":"board.go"}]}""", Link Path "internal/board/board.go" [ Text "board.go" ] )
                , ( "other link", """{"kind":"link","link":"other","target":"mailto:a@b.c","inlines":[{"kind":"text","text":"mail"}]}""", Link Other "mailto:a@b.c" [ Text "mail" ] )
                , ( "emphasis inside strong", """{"kind":"strong","inlines":[{"kind":"emphasis","inlines":[{"kind":"text","text":"both"}]}]}""", Strong [ Emphasis [ Text "both" ] ] )
                ]
            )
        , describe "a doc that is not a tree fails"
            (List.map fails
                [ ( "a block of an unknown kind", """[{"kind":"video","inlines":[]}]""" )
                , ( "an inline of an unknown kind", """[{"kind":"paragraph","inlines":[{"kind":"blink","text":"x"}]}]""" )
                , ( "a link of an unknown link kind", """[{"kind":"paragraph","inlines":[{"kind":"link","link":"ftp","target":"t","inlines":[]}]}]""" )
                , ( "a table with an unknown alignment", """[{"kind":"table","align":["justify"],"head":[],"rows":[]}]""" )
                , ( "a node with no kind", """[{"inlines":[]}]""" )
                ]
            )
        ]


encodeSuite : Test
encodeSuite =
    describe "encode"
        [ test "is the inverse of decoder for a doc holding every kind of node" <|
            \_ ->
                RichText.encode everything
                    |> Decode.decodeValue RichText.decoder
                    |> Expect.equal (Ok everything)
        , test "an empty doc round trips" <|
            \_ ->
                RichText.encode []
                    |> Decode.decodeValue RichText.decoder
                    |> Expect.equal (Ok [])
        ]


fromTextSuite : Test
fromTextSuite =
    describe "fromText"
        [ test "a line is one paragraph of one text" <|
            \_ ->
                RichText.fromText "Which port?"
                    |> Expect.equal [ Paragraph [ Text "Which port?" ] ]
        , test "lines are texts with a break between them and none after the last" <|
            \_ ->
                RichText.fromText "Where it stands.\nWhat waits on it.\nLast."
                    |> Expect.equal [ Paragraph [ Text "Where it stands.", Break, Text "What waits on it.", Break, Text "Last." ] ]
        , test "markdown characters stay literal text" <|
            \_ ->
                RichText.fromText "run `go test` for **all**"
                    |> Expect.equal [ Paragraph [ Text "run `go test` for **all**" ] ]
        ]


everything : RichText.Doc
everything =
    [ Heading 2 [ Text "Title" ]
    , Paragraph [ Text "a ", Emphasis [ Text "b" ], Strong [ Strike [ Text "c" ] ], Code "d", Break, Link Web "https://example.com" [ Text "w" ], Link Path "a/b.go" [ Text "p" ], Link Other "x" [ Text "o" ] ]
    , ListBlock { ordered = True, start = 4, items = [ { task = Nothing, blocks = [ Paragraph [ Text "one" ] ] }, { task = Just True, blocks = [] }, { task = Just False, blocks = [ Rule ] } ] }
    , ListBlock { ordered = False, start = 0, items = [ { task = Nothing, blocks = [ Paragraph [ Text "bullet" ] ] } ] }
    , Quote [ Paragraph [ Text "q" ], Quote [ Paragraph [ Text "nested" ] ] ]
    , CodeBlock { language = "go", tokens = [ { class = "kd", text = "func" }, { class = "", text = " main" } ] }
    , CodeBlock { language = "", tokens = [ { class = "", text = "plain" } ] }
    , Table { align = [ AlignLeft, AlignCenter, AlignRight, AlignNone ], head = [ [ Text "a" ], [ Text "b" ], [ Text "c" ], [ Text "d" ] ], rows = [ [ [ Text "1" ], [ Code "2" ], [], [ Text "4" ] ] ] }
    , Rule
    ]


decodes : ( String, String, RichText.Doc ) -> Test
decodes ( name, json, want ) =
    test name <|
        \_ ->
            Decode.decodeString RichText.decoder json
                |> Expect.equal (Ok want)


decodesInline : ( String, String, Inline ) -> Test
decodesInline ( name, inlineJson, want ) =
    test name <|
        \_ ->
            Decode.decodeString RichText.decoder ("""[{"kind":"paragraph","inlines":[""" ++ inlineJson ++ "]}]")
                |> Expect.equal (Ok [ Paragraph [ want ] ])


fails : ( String, String ) -> Test
fails ( name, json ) =
    test name <|
        \_ ->
            Decode.decodeString RichText.decoder json
                |> Result.toMaybe
                |> Expect.equal Nothing
