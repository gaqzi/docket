module Threads.RepeatedTitles exposing (Above, Box, CardTexts, DetailTexts, EarlierTexts, Finder, Seen, Stood, above, briefing, card, earlier, none, optionBox)

{-| A bead's title, written in brackets after its id, is shown once in a card:
where the same id with the same words stands above, and no other words have
stood for that id, the bracket and the white space before it are left out. A
bracket that holds a link stays, and one of more than 500 characters is no
title. A text is shown as written when leaving its brackets out would change the
ids or file paths read in it. A card's suggestion, options and detail titles,
with the headings of the option boxes, are all as written when an id has a
bracket in one of them and none, or another, elsewhere. This module holds those
rules and the order in which the texts of a source and its cards are read.

A plain text comes out as its pieces, one more for each bracket left out inside
it, so that each is linked on its own and an id stays a link. A doc with nothing
left out comes out as the very value given, which `Html.Lazy` can skip.

-}

import Array exposing (Array)
import Dict exposing (Dict)
import Kit.Linkify as Linkify
import Kit.RichText as RichText exposing (Block(..), Inline(..))
import Set
import State.Snapshot as Snapshot


{-| What stands above a card, as one String, which lazy compares by its value: a
line for each id, with a tab and its words after the id when only one title has
stood for it. seenIn reads it back.
-}
type alias Above =
    String


none : Above
none =
    ""


{-| What tells the bead ids of a text, as for its links.
-}
type alias Finder a =
    { a | project : String, prefixes : List String }


{-| What has stood above, by bead id.
-}
type alias Seen =
    Dict String Stood


{-| The titles that have stood for one id: the only one, by its words, or
several different ones, after which every bracket of the id stays.
-}
type Stood
    = Only String
    | Several


type alias DetailTexts =
    { detail : Snapshot.Detail
    , title : List String
    , body : RichText.Doc
    }


{-| The box with an option's details.
-}
type alias Box =
    { heading : String
    , details : List DetailTexts
    }


{-| The texts of a card as they are shown. `quoted` is the earlier question it
follows, `options` are in the card's order, `asWritten` says that they, the
headings of their boxes, the suggestion and the detail titles are shown as
written, and `atOptions` is what the box with an option's details reads on from.
-}
type alias CardTexts =
    { quoted : String
    , question : List String
    , recommendation : List String
    , why : RichText.Doc
    , options : List ( String, List String )
    , asWritten : Bool
    , details : List DetailTexts
    , atOptions : Seen
    }


{-| The texts of an opened earlier card. An option holds the option as written,
as it is shown, and its details; `others` are the details of no shown option.
The options, the suggestion and the detail titles are as written under the same
rule as a card's.
-}
type alias EarlierTexts =
    { quoted : String
    , briefing : RichText.Doc
    , options : List { option : String, words : List String, details : List DetailTexts }
    , recommendation : List String
    , why : RichText.Doc
    , others : List DetailTexts
    }


{-| What stands above every card of a source: its heading and the first line of
its briefing. An empty title is one the heading does not show.
-}
above : Finder a -> String -> String -> RichText.Doc -> Above
above finder source title doc =
    (topOfSource finder source title doc).seen
        |> Dict.toList
        |> List.map aboveLine
        |> String.join "\n"


aboveLine : ( String, Stood ) -> String
aboveLine ( beadId, stood ) =
    case stood of
        Only words ->
            beadId ++ "\t" ++ words

        Several ->
            beadId


{-| The first line of a source's briefing and the rest, as they are shown.
-}
briefing : Finder a -> String -> String -> RichText.Doc -> { line : Maybe (List Inline), rest : RichText.Doc }
briefing finder source title doc =
    let
        top : { seen : Seen, line : Maybe (List Inline), rest : RichText.Doc }
        top =
            topOfSource finder source title doc
    in
    { line = top.line, rest = Tuple.second (readDoc finder top.seen top.rest) }


{-| The heading and the first line read, and the rest of the briefing not yet.
-}
topOfSource : Finder a -> String -> String -> RichText.Doc -> { seen : Seen, line : Maybe (List Inline), rest : RichText.Doc }
topOfSource finder source title doc =
    let
        titled : Seen
        titled =
            if title == "" then
                Dict.empty

            else
                Dict.singleton source (Only (normalised title))

        drawn : String
        drawn =
            if title == "" then
                source

            else
                source ++ ": " ++ title

        -- The heading is shown as written, so only the titles read in it are kept.
        heading : Seen
        heading =
            Tuple.first (readString finder titled drawn)
    in
    case RichText.firstLine doc of
        Just ( line, rest ) ->
            if startsQuoted doc then
                { seen = heading, line = Just line, rest = rest }

            else
                let
                    ( seen, shown ) =
                        readInlines finder heading line
                in
                { seen = seen, line = Just shown, rest = rest }

        Nothing ->
            { seen = heading, line = Nothing, rest = doc }


{-| Whether a doc's first line is that of a markdown quote.
-}
startsQuoted : RichText.Doc -> Bool
startsQuoted doc =
    case doc of
        (Quote _) :: _ ->
            True

        (ListBlock list) :: _ ->
            case list.items of
                item :: _ ->
                    startsQuoted item.blocks

                [] ->
                    False

        _ ->
            False


{-| A card's texts as they are shown under what stands above it, read in the
order they stand in.
-}
card : Finder a -> Above -> Snapshot.Card -> CardTexts
card finder standing shown =
    let
        ( atQuoted, quoted ) =
            readString finder (seenIn standing) (Maybe.withDefault "" (Maybe.map .question shown.follows))

        ( atQuestion, question ) =
            readString finder atQuoted shown.question

        ( atRecommendation, recommendation ) =
            readString finder atQuestion shown.recommendation

        ( atWhy, why ) =
            readDoc finder atRecommendation shown.whyDoc

        ( atOptions, options ) =
            mapAccum (readString finder) atWhy shown.options

        asWritten : Bool
        asWritten =
            staysWritten finder (writtenGroup shown)

        ( _, titles ) =
            mapAccum
                (\seen detail ->
                    let
                        ( atTitle, title ) =
                            readString finder seen detail.title
                    in
                    ( atTitle, ( atTitle, title, detail ) )
                )
                atOptions
                shown.details
    in
    { quoted = String.concat quoted
    , question = question
    , recommendation =
        if asWritten then
            [ shown.recommendation ]

        else
            recommendation
    , why = why
    , options =
        if asWritten then
            List.map (\option -> ( option, [ option ] )) shown.options

        else
            List.map2 Tuple.pair shown.options options
    , asWritten = asWritten
    , details =
        List.map
            (\( atTitle, title, detail ) ->
                titleAsShown asWritten
                    { detail = detail, title = title, body = Tuple.second (readDoc finder atTitle detail.bodyDoc) }
            )
            titles
    , atOptions = atOptions
    }


{-| The box with the details of an option, read on from the card's options.
-}
optionBox : Finder a -> CardTexts -> String -> Box
optionBox finder texts option =
    let
        ( atHeading, heading ) =
            readString finder texts.atOptions option

        ( _, details ) =
            texts.details
                |> List.map .detail
                |> List.filter (\detail -> detail.option == Just option)
                |> mapAccum (readDetail finder) atHeading
    in
    { heading =
        if texts.asWritten then
            option

        else
            String.concat heading
    , details = List.map (titleAsShown texts.asWritten) details
    }


{-| The opened earlier card of a quote, its texts read in the order they are
drawn: the question it quotes itself, the quoted question, then its own.
-}
earlier : Finder a -> Above -> String -> Snapshot.Card -> EarlierTexts
earlier finder standing quotedQuestion shown =
    let
        ( atEarlier, quoted ) =
            readString finder (seenIn standing) (Maybe.withDefault "" (Maybe.map .question shown.follows))

        ( atQuestion, _ ) =
            readString finder atEarlier quotedQuestion

        ( atBriefing, briefingShown ) =
            readDoc finder atQuestion shown.briefingDoc

        ( atOptions, options ) =
            mapAccum
                (\seen option ->
                    let
                        ( atOption, words ) =
                            readString finder seen option

                        ( atDetails, details ) =
                            shown.details
                                |> List.filter (\detail -> detail.option == Just option)
                                |> mapAccum (readDetail finder) atOption
                    in
                    ( atDetails, { option = option, words = words, details = details } )
                )
                atBriefing
                shown.options

        ( atRecommendation, recommendation ) =
            readString finder atOptions shown.recommendation

        ( atWhy, why ) =
            readDoc finder atRecommendation shown.whyDoc

        asWritten : Bool
        asWritten =
            staysWritten finder (writtenGroup shown)

        underNoOption : Snapshot.Detail -> Bool
        underNoOption detail =
            detail.option
                |> Maybe.map (\option -> not (List.member option shown.options))
                |> Maybe.withDefault True

        ( _, others ) =
            mapAccum (readDetail finder) atWhy (List.filter underNoOption shown.details)
    in
    { quoted = String.concat quoted
    , briefing = briefingShown
    , options =
        if asWritten then
            List.map
                (\read -> { read | words = [ read.option ], details = List.map (titleAsShown asWritten) read.details })
                options

        else
            options
    , recommendation =
        if asWritten then
            [ shown.recommendation ]

        else
            recommendation
    , why = why
    , others = List.map (titleAsShown asWritten) others
    }


{-| A card's suggestion, its options and the titles of all its details.
-}
writtenGroup : Snapshot.Card -> List String
writtenGroup shown =
    shown.recommendation :: shown.options ++ List.map .title shown.details


titleAsShown : Bool -> DetailTexts -> DetailTexts
titleAsShown asWritten texts =
    if asWritten then
        { texts | title = [ texts.detail.title ] }

    else
        texts


{-| Whether a card's suggestion, options and detail titles, one group, are shown
as written, as an id has a bracket in one of them and none, or another,
elsewhere: two of them could otherwise read the same and send, or stand for,
different answers. What stands above has no say.
-}
staysWritten : Finder a -> List String -> Bool
staysWritten finder group =
    let
        mentions : List ( String, String )
        mentions =
            List.concatMap (titlesIn finder) group

        different : List comparable -> Int
        different =
            Set.fromList >> Set.size
    in
    different mentions > different (List.map Tuple.first mentions)


{-| Each bead id of a text with the words of the title after it, empty when it
is bare. A text whose brackets do not pair up has no titles.
-}
titlesIn : Finder a -> String -> List ( String, String )
titlesIn finder string =
    let
        leaves : List Leaf
        leaves =
            [ textLeaf string ]

        chars : Array TextChar
        chars =
            textChars leaves

        closing : Dict Int Int
        closing =
            Maybe.withDefault Dict.empty (pairBrackets leaves)

        titleAt : Int -> String
        titleAt end =
            bracketAfter chars closing end
                |> Maybe.map Tuple.second
                |> Maybe.withDefault ""
    in
    List.map (Tuple.mapSecond titleAt) (idEnds finder leaves)


seenIn : Above -> Seen
seenIn standing =
    String.lines standing
        |> List.filter (not << String.isEmpty)
        |> List.map stoodIn
        |> Dict.fromList


stoodIn : String -> ( String, Stood )
stoodIn line =
    case String.split "\t" line of
        [ beadId, words ] ->
            ( beadId, Only words )

        _ ->
            ( line, Several )


{-| A detail's title, then its body.
-}
readDetail : Finder a -> Seen -> Snapshot.Detail -> ( Seen, DetailTexts )
readDetail finder seen detail =
    let
        ( atTitle, title ) =
            readString finder seen detail.title

        ( atBody, body ) =
            readDoc finder atTitle detail.bodyDoc
    in
    ( atBody, { detail = detail, title = title, body = body } )


mapAccum : (state -> a -> ( state, b )) -> state -> List a -> ( state, List b )
mapAccum step start items =
    List.foldl
        (\item ( state, done ) ->
            let
                ( next, made ) =
                    step state item
            in
            ( next, made :: done )
        )
        ( start, [] )
        items
        |> Tuple.mapSecond List.reverse


readString : Finder a -> Seen -> String -> ( Seen, List String )
readString finder seen string =
    case readText finder seen [ textLeaf string ] of
        ( next, Just pieces ) ->
            ( next, List.concat pieces )

        ( next, Nothing ) ->
            ( next, [ string ] )



-- One text


{-| A stretch of one text. The brackets of an inert one are not paired. In a
link's label no id is found, and no bracket that holds any of it is left out.
-}
type alias Leaf =
    { words : String
    , inert : Bool
    , inLabel : Bool
    }


{-| The one leaf of a plain text.
-}
textLeaf : String -> Leaf
textLeaf string =
    { words = string, inert = False, inLabel = False }


{-| A character of a text, and whether it is in a link's label.
-}
type alias TextChar =
    ( Char, Bool )


{-| The rule, over one text: the titles read with it, and, when it leaves a
bracket out, what is left of each leaf in pieces. A text whose brackets do not
pair up is left whole and adds no title. One whose cuts would change the ids or
paths read in it is left whole too, and its titles still count.
-}
readText : Finder a -> Seen -> List Leaf -> ( Seen, Maybe (List (List String)) )
readText finder seen leaves =
    if not (List.any (.words >> String.contains "(") leaves) then
        ( seen, Nothing )

    else
        case pairBrackets leaves of
            Nothing ->
                ( seen, Nothing )

            Just closing ->
                let
                    chars : Array TextChar
                    chars =
                        textChars leaves

                    ( next, cuts ) =
                        List.foldl (readMention chars closing) ( seen, [] ) (idEnds finder leaves)
                in
                if List.isEmpty cuts then
                    ( next, Nothing )

                else
                    let
                        inOrder : List ( Int, Int )
                        inOrder =
                            List.reverse cuts

                        whole : Leaf
                        whole =
                            textLeaf (String.concat (List.map .words leaves))
                    in
                    if keepsReading finder (List.concat (cutLeaves chars inOrder [ whole ])) then
                        ( next, Just (cutLeaves chars inOrder leaves) )

                    else
                        ( next, Nothing )


{-| Whether the pieces left of a text by its cuts, joined, read as the same ids
and paths as they do apart. A cut bracket ends an id or a path, so the pieces
apart hold what the full text holds outside the cut brackets, and no positions
need comparing.
-}
keepsReading : Finder a -> List String -> Bool
keepsReading finder pieces =
    let
        found : String -> List Linkify.Segment
        found string =
            Linkify.split finder.project finder.prefixes string
                |> List.filter
                    (\segment ->
                        case segment of
                            Linkify.Plain _ ->
                                False

                            _ ->
                                True
                    )
    in
    List.concatMap found pieces == found (String.concat pieces)


textChars : List Leaf -> Array TextChar
textChars leaves =
    leaves
        |> List.concatMap (\leaf -> List.map (\c -> ( c, leaf.inLabel )) (String.toList leaf.words))
        |> Array.fromList


{-| Where each "(" that counts is closed; Nothing when the brackets that count
do not pair up.
-}
pairBrackets : List Leaf -> Maybe (Dict Int Int)
pairBrackets leaves =
    let
        pair : ( Char, Bool ) -> { at : Int, open : List Int, pairs : Dict Int Int, stray : Bool } -> { at : Int, open : List Int, pairs : Dict Int Int, stray : Bool }
        pair ( c, inert ) state =
            let
                next : { at : Int, open : List Int, pairs : Dict Int Int, stray : Bool }
                next =
                    { state | at = state.at + 1 }
            in
            if inert then
                next

            else if c == '(' then
                { next | open = state.at :: state.open }

            else if c == ')' then
                case state.open of
                    opened :: outer ->
                        { next | open = outer, pairs = Dict.insert opened state.at state.pairs }

                    [] ->
                        { next | stray = True }

            else
                next

        end : { at : Int, open : List Int, pairs : Dict Int Int, stray : Bool }
        end =
            leaves
                |> List.concatMap (\leaf -> List.map (\c -> ( c, leaf.inert )) (String.toList leaf.words))
                |> List.foldl pair { at = 0, open = [], pairs = Dict.empty, stray = False }
    in
    if end.stray || not (List.isEmpty end.open) then
        Nothing

    else
        Just end.pairs


{-| Each bead id outside link labels and where it ends, in order.
-}
idEnds : Finder a -> List Leaf -> List ( String, Int )
idEnds finder leaves =
    let
        segmentEnd : Linkify.Segment -> ( Int, List ( String, Int ) ) -> ( Int, List ( String, Int ) )
        segmentEnd segment ( at, found ) =
            case segment of
                Linkify.Plain plain ->
                    ( at + codePoints plain, found )

                Linkify.BeadId beadId ->
                    ( at + codePoints beadId, ( beadId, at + codePoints beadId ) :: found )

                Linkify.FilePath file ->
                    ( at + codePoints file.text, found )

        leafEnds : Leaf -> ( Int, List ( String, Int ) ) -> ( Int, List ( String, Int ) )
        leafEnds leaf ( at, found ) =
            if leaf.inLabel then
                ( at + codePoints leaf.words, found )

            else
                List.foldl segmentEnd ( at, found ) (Linkify.split finder.project finder.prefixes leaf.words)
    in
    List.foldl leafEnds ( 0, [] ) leaves
        |> Tuple.second
        |> List.reverse


codePoints : String -> Int
codePoints =
    String.toList >> List.length


{-| The most characters a title has between its brackets. A longer bracket is
left unread, so that deep nesting is not copied once for every id.
-}
longestTitle : Int
longestTitle =
    500


{-| The bracket that follows an id ending at `end`, when it is a title: where it
closes and its words.
-}
bracketAfter : Array TextChar -> Dict Int Int -> Int -> Maybe ( Int, String )
bracketAfter chars closing end =
    let
        opened : Int
        opened =
            skipSpace chars end

        titled : Int -> Maybe ( Int, String )
        titled closed =
            if closed - opened - 1 > longestTitle then
                Nothing

            else
                let
                    words : String
                    words =
                        normalised (slice (opened + 1) closed chars)
                in
                if words == "" then
                    Nothing

                else
                    Just ( closed, words )
    in
    Dict.get opened closing
        |> Maybe.andThen titled


{-| Reads the mention of an id, when a title follows it, and marks it to be cut
when it is the only one read before for the id and it holds no link. Cuts are
kept last first.
-}
readMention : Array TextChar -> Dict Int Int -> ( String, Int ) -> ( Seen, List ( Int, Int ) ) -> ( Seen, List ( Int, Int ) )
readMention chars closing ( beadId, end ) ( seen, cuts ) =
    case bracketAfter chars closing end of
        Just ( closed, words ) ->
            case Dict.get beadId seen of
                Nothing ->
                    ( Dict.insert beadId (Only words) seen, cuts )

                Just (Only only) ->
                    if only /= words then
                        ( Dict.insert beadId Several seen, cuts )

                    else if holdsLabel end (closed + 1) chars then
                        ( seen, cuts )

                    else
                        ( seen, ( end, closed + 1 ) :: cuts )

                Just Several ->
                    ( seen, cuts )

        Nothing ->
            ( seen, cuts )


holdsLabel : Int -> Int -> Array TextChar -> Bool
holdsLabel from to chars =
    Array.slice from to chars |> Array.toList |> List.any Tuple.second


skipSpace : Array TextChar -> Int -> Int
skipSpace chars at =
    case Array.get at chars of
        Just ( c, _ ) ->
            if String.trim (String.fromChar c) == "" then
                skipSpace chars (at + 1)

            else
                at

        Nothing ->
            at


normalised : String -> String
normalised =
    String.words >> String.join " "


slice : Int -> Int -> Array TextChar -> String
slice from to chars =
    Array.slice from to chars |> Array.toList |> List.map Tuple.first |> String.fromList


{-| What is left of each leaf, in pieces, when the cuts, in order, are taken out.
-}
cutLeaves : Array TextChar -> List ( Int, Int ) -> List Leaf -> List (List String)
cutLeaves chars cuts leaves =
    mapAccum
        (\start leaf ->
            let
                end : Int
                end =
                    start + codePoints leaf.words

                ( kept, pieces ) =
                    List.foldl
                        (\( from, to ) ( at, before ) ->
                            if to <= at || from >= end then
                                ( at, before )

                            else if from > at then
                                ( to, slice at from chars :: before )

                            else
                                ( to, before )
                        )
                        ( start, [] )
                        cuts
            in
            ( end
            , List.reverse
                (if kept < end then
                    slice kept end chars :: pieces

                 else
                    pieces
                )
            )
        )
        0
        leaves
        |> Tuple.second



-- Trees


{-| What a walk does with a node: put these in its place, or walk its children
and make the node anew from what comes of them.
-}
type Visit a
    = Put (List a)
    | Into (List a) (List a -> List a)


type alias Frame a =
    { rest : List a
    , before : List a
    , wrap : List a -> List a
    }


{-| Maps a forest in reading order, with a stack of its own so that no depth of
nesting grows the JavaScript stack.
-}
walk : (state -> a -> ( state, Visit a )) -> state -> List a -> ( state, List a )
walk visit state items =
    walkNext visit state items [] []


walkNext : (state -> a -> ( state, Visit a )) -> state -> List a -> List a -> List (Frame a) -> ( state, List a )
walkNext visit state todo done frames =
    case todo of
        item :: rest ->
            case visit state item of
                ( next, Put made ) ->
                    walkNext visit next rest (List.reverse made ++ done) frames

                ( next, Into children wrap ) ->
                    walkNext visit next children [] (Frame rest done wrap :: frames)

        [] ->
            case frames of
                frame :: outer ->
                    walkNext visit state frame.rest (List.reverse (frame.wrap (List.reverse done)) ++ frame.before) outer

                [] ->
                    ( state, List.reverse done )


{-| An inline and whether it is in a link's label.
-}
type alias InlineNode =
    ( Bool, Inline )


{-| The walk into an inline that holds others; Nothing for one that does not.
-}
into : InlineNode -> Maybe (Visit InlineNode)
into ( label, inline ) =
    let
        holding : Bool -> (List Inline -> Inline) -> List Inline -> Maybe (Visit InlineNode)
        holding inLabel toInline children =
            Just
                (Into (List.map (Tuple.pair inLabel) children)
                    (\made ->
                        if List.isEmpty made then
                            []

                        else
                            [ ( label, toInline (List.map Tuple.second made) ) ]
                    )
                )
    in
    case inline of
        Emphasis children ->
            holding label Emphasis children

        Strong children ->
            holding label Strong children

        Strike children ->
            holding label Strike children

        Link kind target children ->
            holding True (Link kind target) children

        Text _ ->
            Nothing

        Code _ ->
            Nothing

        Break ->
            Nothing


readInlines : Finder a -> Seen -> List Inline -> ( Seen, List Inline )
readInlines finder seen inlines =
    let
        nodes : List InlineNode
        nodes =
            List.map (Tuple.pair False) inlines

        collect : List Leaf -> InlineNode -> ( List Leaf, Visit InlineNode )
        collect leaves (( label, inline ) as node) =
            let
                add : Leaf -> ( List Leaf, Visit InlineNode )
                add leaf =
                    ( leaf :: leaves, Put [] )
            in
            case inline of
                Text words ->
                    add { words = words, inert = label, inLabel = label }

                Code words ->
                    add { words = words, inert = True, inLabel = label }

                Break ->
                    add { words = "\n", inert = label, inLabel = label }

                _ ->
                    ( leaves, Maybe.withDefault (Put []) (into node) )

        replace : List (List String) -> InlineNode -> ( List (List String), Visit InlineNode )
        replace left (( label, inline ) as node) =
            case into node of
                Just visit ->
                    ( left, visit )

                Nothing ->
                    case left of
                        pieces :: others ->
                            ( others, Put (List.map (Tuple.pair label) (remade inline pieces)) )

                        [] ->
                            ( [], Put [ node ] )

        ( next, cut ) =
            readText finder seen (List.reverse (Tuple.first (walk collect [] nodes)))
    in
    case cut of
        Just pieces ->
            ( next, List.map Tuple.second (Tuple.second (walk replace pieces nodes)) )

        Nothing ->
            ( next, inlines )


{-| A leaf inline made of what is left of it.
-}
remade : Inline -> List String -> List Inline
remade inline pieces =
    case inline of
        Text _ ->
            List.map Text pieces

        Code _ ->
            List.map Code pieces

        _ ->
            if List.isEmpty pieces then
                []

            else
                [ inline ]


type BlockNode
    = Whole Block
    | ListItem RichText.Item


{-| A doc's paragraphs, headings, list items and table cells, each a text, read
in order. Quotes and code blocks are left whole and add no title.
-}
readDoc : Finder a -> Seen -> RichText.Doc -> ( Seen, RichText.Doc )
readDoc finder seen doc =
    let
        visit : Seen -> BlockNode -> ( Seen, Visit BlockNode )
        visit before node =
            case node of
                ListItem item ->
                    ( before
                    , Into (List.map Whole item.blocks)
                        (\made -> [ ListItem { item | blocks = blocksOf made } ])
                    )

                Whole (Paragraph inlines) ->
                    readInlines finder before inlines
                        |> Tuple.mapSecond (\left -> Put [ Whole (Paragraph left) ])

                Whole (Heading level inlines) ->
                    readInlines finder before inlines
                        |> Tuple.mapSecond (\left -> Put [ Whole (Heading level left) ])

                Whole (ListBlock list) ->
                    ( before
                    , Into (List.map ListItem list.items)
                        (\made -> [ Whole (ListBlock { list | items = itemsOf made }) ])
                    )

                Whole (Table cells) ->
                    let
                        ( atHead, head ) =
                            mapAccum (readInlines finder) before cells.head

                        ( atRows, rows ) =
                            mapAccum (mapAccum (readInlines finder)) atHead cells.rows
                    in
                    ( atRows, Put [ Whole (Table { cells | head = head, rows = rows }) ] )

                Whole (Quote _) ->
                    ( before, Put [ node ] )

                Whole (CodeBlock _) ->
                    ( before, Put [ node ] )

                Whole Rule ->
                    ( before, Put [ node ] )

        ( read, nodes ) =
            walk visit seen (List.map Whole doc)

        shown : RichText.Doc
        shown =
            blocksOf nodes
    in
    -- The very value given when nothing is cut, so that lazy can skip it.
    if shown == doc then
        ( read, doc )

    else
        ( read, shown )


blocksOf : List BlockNode -> List Block
blocksOf =
    List.filterMap
        (\node ->
            case node of
                Whole block ->
                    Just block

                ListItem _ ->
                    Nothing
        )


itemsOf : List BlockNode -> List RichText.Item
itemsOf =
    List.filterMap
        (\node ->
            case node of
                ListItem item ->
                    Just item

                Whole _ ->
                    Nothing
        )
