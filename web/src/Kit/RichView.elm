module Kit.RichView exposing (Anchor, FoldEvent(..), LinkEvent, Links, beadLink, beadTag, eventLinks, fromFoldEvent, fromLinkEvent, lazyRichText, linkedPieces, mapLinks, plainText, richText, richTextEvents, textLinks, viewBlocks, viewInlines, viewPieces)

{-| How the page draws text: its blocks, links, files and beads.
-}

import Html exposing (Attribute, Html, a, blockquote, br, code, div, em, hr, input, li, ol, p, pre, s, span, strong, table, tbody, td, text, th, thead, tr, ul)
import Html.Attributes exposing (attribute, checked, class, disabled, href, rel, start, target, type_)
import Html.Events exposing (custom, on)
import Html.Lazy
import Json.Decode as Decode exposing (Decoder)
import Kit.Linkify as Linkify exposing (Segment(..))
import Kit.RichText as RichText exposing (Align(..), Block(..), Inline(..), LinkKind(..))


{-| The text of an inline of a tree made by RichText.fromText, or cut from one.
-}
plainText : Inline -> Html msg
plainText inline =
    case inline of
        Text words ->
            text words

        _ ->
            text ""


{-| What the links in a text send: the bead ids of the known prefixes and the
file paths under the project.
-}
type alias Links msg =
    { prefixes : List String
    , onBead : String -> msg
    , onBeadHover : String -> Anchor -> msg
    , onBeadLeave : msg
    , project : String
    , onFile : String -> Maybe Int -> msg
    , linkFiles : Bool -- False draws the names of files as plain text
    }


{-| What a link in a briefing asks for, before it is turned into the page's message.
-}
type LinkEvent
    = OpenBead String
    | HoverBead String Anchor
    | LeaveBead
    | OpenFile String (Maybe Int)


{-| A doc drawn lazily, from values that stay the same while the owner types.
-}
lazyRichText : Links msg -> RichText.Doc -> Html msg
lazyRichText links doc =
    Html.map (fromLinkEvent links) (lazyRichTextEvents doc links.prefixes links.project)


lazyRichTextEvents : RichText.Doc -> List String -> String -> Html LinkEvent
lazyRichTextEvents =
    Html.Lazy.lazy3 (\doc prefixes project -> richTextEvents doc prefixes project)


{-| What a fold, a source's briefing or a waiting message, asks for: what a
link in it does, or to open or close its rest.
-}
type FoldEvent
    = Followed LinkEvent
    | Toggled Bool


fromFoldEvent : Links msg -> (Bool -> msg) -> FoldEvent -> msg
fromFoldEvent links onToggle event =
    case event of
        Followed followed ->
            fromLinkEvent links followed

        Toggled open ->
            onToggle open


{-| The page's message for a link event. Links make `LinkEvent`s inside the lazy
nodes, because the page's message functions are new each draw and would defeat them.
-}
fromLinkEvent : Links msg -> LinkEvent -> msg
fromLinkEvent links event =
    case event of
        OpenBead beadId ->
            links.onBead beadId

        HoverBead beadId anchor ->
            links.onBeadHover beadId anchor

        LeaveBead ->
            links.onBeadLeave

        OpenFile path line ->
            links.onFile path line


eventLinks : List String -> String -> Links LinkEvent
eventLinks prefixes project =
    { prefixes = prefixes
    , onBead = OpenBead
    , onBeadHover = HoverBead
    , onBeadLeave = LeaveBead
    , project = project
    , onFile = OpenFile
    , linkFiles = True
    }


{-| The same links, each of whose messages is put through `toMsg`.
-}
mapLinks : (a -> msg) -> Links a -> Links msg
mapLinks toMsg links =
    { prefixes = links.prefixes
    , onBead = links.onBead >> toMsg
    , onBeadHover = \id anchor -> toMsg (links.onBeadHover id anchor)
    , onBeadLeave = toMsg links.onBeadLeave
    , project = links.project
    , onFile = \path line -> toMsg (links.onFile path line)
    , linkFiles = links.linkFiles
    }


richTextEvents : RichText.Doc -> List String -> String -> Html LinkEvent
richTextEvents doc prefixes project =
    richText (eventLinks prefixes project) doc


{-| Where a bead link sits on the page: its left edge and its bottom edge, in
pixels from the page's top left.
-}
type alias Anchor =
    { left : Float
    , bottom : Float
    }


{-| Reads the anchor from an event's target by summing the offsets up its offset parents.
-}
anchorDecoder : Decoder Anchor
anchorDecoder =
    Decode.field "target"
        (Decode.map2 (\( left, top ) height -> { left = left, bottom = top + height })
            offsetSum
            (Decode.field "offsetHeight" Decode.float)
        )


offsetSum : Decoder ( Float, Float )
offsetSum =
    Decode.map3
        (\left top parent -> ( left + Tuple.first parent, top + Tuple.second parent ))
        (Decode.field "offsetLeft" Decode.float)
        (Decode.field "offsetTop" Decode.float)
        (Decode.oneOf
            [ Decode.field "offsetParent" (Decode.lazy (\_ -> offsetSum))
            , Decode.succeed ( 0, 0 )
            ]
        )


{-| A text with the bead ids of the known prefixes drawn as links that send the id
and tell when the pointer is on them, and the file paths as links that send the path.
-}
textLinks :
    { a
        | prefixes : List String
        , onBead : String -> msg
        , onBeadHover : String -> Anchor -> msg
        , onBeadLeave : msg
        , project : String
        , onFile : String -> Maybe Int -> msg
    }
    -> String
    -> List (Html msg)
textLinks config =
    textSegments (\file -> fileLink config file [ text file.text ]) config


{-| The text with its bead ids drawn as links, and each file path as the given
function draws it.
-}
textSegments :
    ({ text : String, path : String, line : Maybe Int } -> Html msg)
    ->
        { a
            | prefixes : List String
            , onBead : String -> msg
            , onBeadHover : String -> Anchor -> msg
            , onBeadLeave : msg
            , project : String
        }
    -> String
    -> List (Html msg)
textSegments viewPath config text_ =
    Linkify.split config.project config.prefixes text_
        |> List.map
            (\segment ->
                case segment of
                    Plain plain ->
                        text plain

                    BeadId beadId ->
                        beadLink config beadId [ text beadId ]

                    FilePath file ->
                        viewPath file
            )


{-| A file path in a doc: a link to the file, or its pieces alone where files are
not linked.
-}
docFile : Links msg -> { text : String, path : String, line : Maybe Int } -> List (Html msg) -> Html msg
docFile links file children =
    if links.linkFiles then
        fileLink links file children

    else
        span [] children


docText : Links msg -> String -> List (Html msg)
docText links =
    textSegments (\file -> docFile links file [ text file.text ]) links


{-| The pieces of a text, each linked on its own.
-}
linkedPieces :
    { a
        | prefixes : List String
        , onBead : String -> msg
        , onBeadHover : String -> Anchor -> msg
        , onBeadLeave : msg
        , project : String
        , onFile : String -> Maybe Int -> msg
    }
    -> List String
    -> List (Html msg)
linkedPieces config =
    List.concatMap (textLinks config)


beadLink :
    { a
        | onBead : String -> msg
        , onBeadHover : String -> Anchor -> msg
        , onBeadLeave : msg
    }
    -> String
    -> List (Html msg)
    -> Html msg
beadLink config beadId children =
    a
        [ attribute "data-part" "bead-link"
        , class "bead-link"
        , href "#"
        , custom "click" (Decode.succeed { message = config.onBead beadId, stopPropagation = True, preventDefault = True })
        , on "mouseenter" (Decode.map (config.onBeadHover beadId) anchorDecoder)
        , on "mouseleave" (Decode.succeed config.onBeadLeave)
        ]
        children


fileLink : { a | onFile : String -> Maybe Int -> msg } -> { text : String, path : String, line : Maybe Int } -> List (Html msg) -> Html msg
fileLink config file children =
    a
        [ attribute "data-part" "file-link"
        , class "file-link"
        , href "#"
        , custom "click" (Decode.succeed { message = config.onFile file.path file.line, stopPropagation = True, preventDefault = True })
        ]
        children


{-| A doc drawn as elements, with the bead ids of the known prefixes and the
file paths in its text, inline code and code blocks drawn as links.
-}
richText : Links msg -> RichText.Doc -> Html msg
richText links doc =
    div [ attribute "data-part" "rich-text" ] (viewBlocks links doc)


{-| What one node of a tree draws: its elements, or its children and how to
wrap what they draw.
-}
type Node a msg
    = Leaf (List (Html msg))
    | Branch (List a) (List (Html msg) -> List (Html msg))


{-| A node whose children are being drawn: the siblings still to draw, what the
earlier ones drew (last first) and the node's own wrapping.
-}
type alias Frame a msg =
    { rest : List a
    , before : List (Html msg)
    , wrap : List (Html msg) -> List (Html msg)
    }


{-| The elements of a forest, drawn with a stack of its own so that no depth of
nesting grows the JavaScript stack.
-}
drawTree : (a -> Node a msg) -> List a -> List (Html msg)
drawTree node items =
    drawNext node items [] []


{-| Draws the siblings left to do, then goes back to the nodes that hold them.
`drawn` is what the earlier siblings drew, last first.
-}
drawNext : (a -> Node a msg) -> List a -> List (Html msg) -> List (Frame a msg) -> List (Html msg)
drawNext node todo drawn frames =
    case todo of
        item :: rest ->
            case node item of
                Leaf html ->
                    drawNext node rest (List.reverse html ++ drawn) frames

                Branch children wrap ->
                    drawNext node children [] (Frame rest drawn wrap :: frames)

        [] ->
            case frames of
                frame :: outer ->
                    drawNext node frame.rest (List.reverse (frame.wrap (List.reverse drawn)) ++ frame.before) outer

                [] ->
                    List.reverse drawn


{-| A node of a doc: a block, or an item of a list.
-}
type BlockNode
    = Whole Block
    | ListItem RichText.Item


{-| The elements of a list of blocks, in order.
-}
viewBlocks : Links msg -> List Block -> List (Html msg)
viewBlocks links blocks =
    drawTree (blockNode links) (List.map Whole blocks)


{-| What a block or a list item draws.
-}
blockNode : Links msg -> BlockNode -> Node BlockNode msg
blockNode links node =
    case node of
        ListItem item ->
            Branch (List.map Whole item.blocks) (\inside -> [ li [] (viewCheckbox item.task ++ inside) ])

        Whole (Paragraph inlines) ->
            Leaf [ p [] (viewInlines links inlines) ]

        Whole (Heading level inlines) ->
            Leaf [ div [ class "md-heading", attribute "data-level" (String.fromInt level) ] (viewInlines links inlines) ]

        Whole (ListBlock list) ->
            Branch (List.map ListItem list.items)
                (\items ->
                    if list.ordered then
                        [ ol [ start list.start ] items ]

                    else
                        [ ul [] items ]
                )

        Whole (Quote blocks) ->
            Branch (List.map Whole blocks) (\inside -> [ blockquote [] inside ])

        Whole (CodeBlock codeBlock) ->
            Leaf [ pre [] [ code [] (viewTokens links codeBlock.tokens) ] ]

        Whole (Table cells) ->
            Leaf [ viewTable links cells ]

        Whole Rule ->
            Leaf [ hr [] [] ]


viewCheckbox : Maybe Bool -> List (Html msg)
viewCheckbox task =
    case task of
        Just ticked ->
            [ input [ type_ "checkbox", disabled True, checked ticked ] [] ]

        Nothing ->
            []


viewTable : Links msg -> { align : List Align, head : List (List Inline), rows : List (List (List Inline)) } -> Html msg
viewTable links cells =
    table []
        [ thead [] [ tr [] (viewCells links th cells.align cells.head) ]
        , tbody [] (List.map (\row -> tr [] (viewCells links td cells.align row)) cells.rows)
        ]


viewCells : Links msg -> (List (Attribute msg) -> List (Html msg) -> Html msg) -> List Align -> List (List Inline) -> List (Html msg)
viewCells links cell aligns row =
    List.indexedMap
        (\column inlines ->
            cell (alignAttribute (aligns |> List.drop column |> List.head |> Maybe.withDefault AlignNone)) (viewInlines links inlines)
        )
        row


alignAttribute : Align -> List (Attribute msg)
alignAttribute align =
    case align of
        AlignLeft ->
            [ attribute "align" "left" ]

        AlignCenter ->
            [ attribute "align" "center" ]

        AlignRight ->
            [ attribute "align" "right" ]

        AlignNone ->
            []


viewInlines : Links msg -> List Inline -> List (Html msg)
viewInlines links inlines =
    drawTree (inlineNode links) inlines


{-| What an inline draws. Docket searches the same texts for paths, in
SearchedTexts of internal/richtext/paths.go: change both together.
-}
inlineNode : Links msg -> Inline -> Node Inline msg
inlineNode links inline =
    case inline of
        Text plain ->
            Leaf (docText links plain)

        Code plain ->
            Leaf [ code [] (docText links plain) ]

        Emphasis inlines ->
            Branch inlines (\inside -> [ em [] inside ])

        Strong inlines ->
            Branch inlines (\inside -> [ strong [] inside ])

        Strike inlines ->
            Branch inlines (\inside -> [ s [] inside ])

        Link kind linkTarget label ->
            Leaf (viewLink kind linkTarget (drawTree labelNode label))

        Break ->
            Leaf [ br [] [] ]


viewLink : LinkKind -> String -> List (Html msg) -> List (Html msg)
viewLink kind linkTarget label =
    case kind of
        Web ->
            if isHttp linkTarget then
                [ a [ href linkTarget, target "_blank", rel "noopener noreferrer" ] label ]

            else
                label

        Path ->
            [ span [ attribute "data-part" "path-link", class "path-link", attribute "data-target" linkTarget ] label ]

        Other ->
            label


isHttp : String -> Bool
isHttp linkTarget =
    let
        lowered : String
        lowered =
            String.toLower (String.left 8 linkTarget)
    in
    String.startsWith "http://" lowered || String.startsWith "https://" lowered


{-| What an inline of a link's label draws, with no bead ids drawn as links: a
link cannot hold a link. No paths are linked either, and SearchedTexts of
internal/richtext/paths.go leaves a label out to match.
-}
labelNode : Inline -> Node Inline msg
labelNode inline =
    case inline of
        Text plain ->
            Leaf [ text plain ]

        Code plain ->
            Leaf [ code [] [ text plain ] ]

        Emphasis inner ->
            Branch inner (\inside -> [ em [] inside ])

        Strong inner ->
            Branch inner (\inside -> [ strong [] inside ])

        Strike inner ->
            Branch inner (\inside -> [ s [] inside ])

        Link _ _ inner ->
            Branch inner identity

        Break ->
            Leaf [ br [] [] ]


{-| The tokens of a code block, a bead id over the block's whole text drawn as
one link around the pieces of the tokens it covers.
-}
viewTokens : Links msg -> List RichText.Token -> List (Html msg)
viewTokens links tokens =
    tokens
        |> List.map .text
        |> String.concat
        |> Linkify.split links.project links.prefixes
        |> segmentPieces tokens
        |> List.concatMap
            (\( segment, pieces ) ->
                case segment of
                    Plain _ ->
                        viewPieces pieces

                    BeadId beadId ->
                        [ beadLink links beadId (viewPieces pieces) ]

                    FilePath file ->
                        [ docFile links file (viewPieces pieces) ]
            )


{-| A token with its characters listed once, so cutting it costs what it cuts.
-}
type alias Chunk =
    { token : RichText.Token
    , chars : List Char
    , size : Int
    , whole : Bool
    }


toChunk : RichText.Token -> Chunk
toChunk token =
    let
        chars : List Char
        chars =
            String.toList token.text
    in
    { token = token, chars = chars, size = List.length chars, whole = True }


{-| What is left of a chunk as a token: the token itself while uncut.
-}
wholePiece : Chunk -> RichText.Token
wholePiece chunk =
    if chunk.whole then
        chunk.token

    else
        let
            token : RichText.Token
            token =
                chunk.token
        in
        { token | text = String.fromList chunk.chars }


{-| The tokens, cut where each segment ends and paired with the segment they fall in.
One pass over the characters: each is listed once and cut off once.
-}
segmentPieces : List RichText.Token -> List Segment -> List ( Segment, List RichText.Token )
segmentPieces tokens segments =
    cutSegments segments (firstSize segments) [] [] (List.map toChunk tokens)


{-| Takes chunks into the current segment until it has its characters, then
closes it and goes on to the next. Pieces and finished segments are kept
in reverse. The current segment is the head of the segments.
-}
cutSegments :
    List Segment
    -> Int
    -> List RichText.Token
    -> List ( Segment, List RichText.Token )
    -> List Chunk
    -> List ( Segment, List RichText.Token )
cutSegments segments remaining pieces done chunks =
    case ( segments, chunks ) of
        ( [], _ ) ->
            List.reverse done

        ( segment :: more, chunk :: rest ) ->
            if remaining <= 0 then
                cutSegments more (firstSize more) [] (( segment, List.reverse pieces ) :: done) chunks

            else if chunk.size <= remaining then
                cutSegments segments (remaining - chunk.size) (wholePiece chunk :: pieces) done rest

            else
                let
                    token : RichText.Token
                    token =
                        chunk.token

                    cut : RichText.Token
                    cut =
                        { token | text = String.fromList (List.take remaining chunk.chars) }

                    left : Chunk
                    left =
                        { chunk | chars = List.drop remaining chunk.chars, size = chunk.size - remaining, whole = False }
                in
                cutSegments more (firstSize more) [] (( segment, List.reverse (cut :: pieces) ) :: done) (left :: rest)

        ( segment :: more, [] ) ->
            cutSegments more (firstSize more) [] (( segment, List.reverse pieces ) :: done) []


firstSize : List Segment -> Int
firstSize segments =
    case segments of
        segment :: _ ->
            charCount (segmentText segment)

        [] ->
            0


segmentText : Segment -> String
segmentText segment =
    case segment of
        Plain plain ->
            plain

        BeadId beadId ->
            beadId

        FilePath file ->
            file.text


charCount : String -> Int
charCount =
    String.toList >> List.length


viewPieces : List RichText.Token -> List (Html msg)
viewPieces =
    List.map
        (\token ->
            if token.class == "" then
                text token.text

            else
                span [ class ("tok-" ++ token.class) ] [ text token.text ]
        )


beadTag : String -> Html msg
beadTag label =
    span [ attribute "data-part" "label", class "bead-tag" ] [ text label ]
