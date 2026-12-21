module RichTextTest exposing (suite)

import Expect
import Json.Decode as Decode
import RichText exposing (Align(..), Block(..), Inline(..), LinkKind(..))
import Test exposing (Test, describe, test)


suite : Test
suite =
    describe "RichText"
        [ decoderSuite
        , encodeSuite
        , fromTextSuite
        ]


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
