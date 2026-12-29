module Threads.CardView exposing (Answer(..), CardConfig, Drawn, Earlier(..), Place(..), buttonIds, card, detailId, drawnAs, notedCard, optionDetailsId)

{-| How a card is drawn: its heading, the earlier ask it quotes, its suggestion,
options, field and details. Every function here is pure.
-}

import Html exposing (Attribute, Html, article, button, details, div, h3, span, strong, summary, text, textarea)
import Html.Attributes exposing (attribute, class, cols, disabled, id, placeholder, rows, type_, value)
import Html.Events exposing (custom, on, onClick, onInput, preventDefaultOn)
import Html.Keyed as Keyed
import Html.Lazy
import Json.Decode as Decode exposing (Decoder)
import Kit.Controls exposing (ShiftKey, keycap, keycapIf, keycapOf, onPlainEnter, openAttributes, toggledOpen, unsentLabel, viewHint)
import Kit.Keys as Keys
import Kit.RichText as RichText exposing (Block(..), Inline)
import Kit.RichView exposing (LinkEvent, Links, eventLinks, fromLinkEvent, lazyRichText, linkedPieces, richTextEvents, viewInlines)
import State.Snapshot as Snapshot
import Threads.RepeatedTitles as RepeatedTitles


{-| How a card is answered: not yet, by picking an option, by typing, or parked.
-}
type Answer
    = Open
    | Picked String
    | Typed String
    | Parked


{-| Where the owner's attention is on a card: nowhere, on it, typing in it, the
card to start with, or one of those (the second argument) on a card a press not
yet released keeps in the shape it had (the first).
-}
type Place
    = NoPlace
    | Focused
    | Typing String
    | StartHere
    | Held Drawn Place


{-| What a card's shape depends on: whether it is folded to its question, whether
it shows park, its field and Use, and the text of its typed answer, if it has one.
-}
type alias Drawn =
    { folded : Bool
    , controls : Bool
    , typed : Maybe String
    }


{-| The shape a card with that answer is drawn in at that place: the recorded one
when a press holds it. A parked card folds unless the owner is on it;
typing is a place of its own, so a parked card typed in keeps its field. An
answered or parked card shows its controls only while the owner is on it.
-}
drawnAs : Answer -> Place -> Drawn
drawnAs answer place =
    case place of
        Held drawn _ ->
            drawn

        _ ->
            { folded = answer == Parked && (place == NoPlace || place == StartHere)
            , controls = answer == Open || isOn place
            , typed =
                case answer of
                    Typed typed ->
                        Just typed

                    _ ->
                        Nothing
            }


{-| Whether the owner is on the card: focused on it or typing in it.
-}
isOn : Place -> Bool
isOn place =
    case place of
        Focused ->
            True

        Typing _ ->
            True

        _ ->
            False


{-| The place whose marks, tags, keycaps and field value a card shows.
-}
markedPlace : Place -> Place
markedPlace place =
    case place of
        Held _ live ->
            markedPlace live

        _ ->
            place


{-| The DOM ids of every button that picks, parks or uses on the card.
-}
buttonIds : Snapshot.Card -> List String
buttonIds shown =
    parkButtonId shown.id
        :: useButtonId shown.id
        :: List.indexedMap (\index _ -> optionButtonId shown.id index) shown.options


parkButtonId : String -> String
parkButtonId cardId =
    "park-" ++ cardId


useButtonId : String -> String
useButtonId cardId =
    "use-" ++ cardId


{-| By position, as two options can read the same.
-}
optionButtonId : String -> Int -> String
optionButtonId cardId index =
    "option-" ++ cardId ++ "-" ++ String.fromInt index


{-| What the quote above a card's question shows: only itself, or the earlier
card it quotes, on its way, here or refused.
-}
type Earlier
    = EarlierShort
    | EarlierLoading
    | EarlierShown Snapshot.Card
    | EarlierRefused String


{-| What one card is drawn from.
-}
type alias CardConfig msg =
    { position : Int
    , card : Snapshot.Card
    , answer : Answer
    , place : Place
    , details : String -> Bool
    , optionDetails : Maybe String
    , onPick : String -> msg
    , onPark : msg
    , onType : String -> msg
    , onUse : msg
    , onEnter : msg
    , onButtonDown : msg
    , onToggle : String -> Bool -> msg
    , onFocus : msg
    , onTypedAnswer : msg
    , onFieldFocus : msg
    , onFieldBlur : msg
    , shift : Maybe (ShiftKey msg) -- Nothing on a computer
    , optionKeys : List String
    , typed : String
    , links : Links msg
    , onPress : Decoder msg
    , earlier : { content : Earlier, onPress : msg }
    , above : RepeatedTitles.Above -- what stands above the card
    }


{-| One card, drawn from the state and the messages it is given, never the model.
`details` says whether a detail, by its title, is shown open.
`optionDetails` is the option whose details show in a box under the options.
A parked card the owner is not on folds to its question, and a click on it sends
`onFocus`. An answered card shows park, its field and Use only while the owner is
on it, and without them a click on it sends `onFocus` too.
A click on a typed answer sends `onTypedAnswer` and goes on to the card.
While its controls are hidden it also sends what `onPress` decodes from its own
mousedown, as the press can change which cards are drawn with them.
A mousedown on an option, park or Use sends `onButtonDown`, which is to change
nothing: see keepsCursor.
-}
card : CardConfig msg -> Html msg
card =
    cardWith False []


{-| A card with marks about its changes: not sent yet, or sending with its
stack, and why the last one was not applied. A locked one has its options,
buttons and answer field disabled.
-}
notedCard : { note | unsent : Bool, sending : Bool, locked : Bool, refused : Maybe String } -> CardConfig msg -> Html msg
notedCard note =
    cardWith
        note.locked
        (List.filterMap identity
            [ if note.unsent then
                Just (div [ attribute "data-part" "unsent", class "unsent" ] [ text (unsentLabel note.sending) ])

              else
                Nothing
            , Maybe.map (\why -> div [ attribute "data-part" "refused", class "refused" ] [ text ("Not applied: " ++ why) ]) note.refused
            ]
        )


{-| The marks come last, so that their coming and going leaves the card's field
where it is.
-}
cardWith : Bool -> List (Html msg) -> CardConfig msg -> Html msg
cardWith locked marks config =
    let
        drawn : Drawn
        drawn =
            drawnAs config.answer config.place

        place : Place
        place =
            markedPlace config.place

        texts : RepeatedTitles.CardTexts
        texts =
            RepeatedTitles.card config.links config.above config.card
    in
    article
        ([ id ("card-" ++ config.card.id)
         , class "card"
         , attribute "data-piece" "card"
         , attribute "data-state" (stateName config.answer)
         , attribute "data-place" (placeName place)
         , on "focusin" (Decode.succeed config.onFocus)
         ]
            -- Folded, it has no control to take focus, bar a link in its question.
            ++ (if drawn.folded then
                    [ onClick config.onFocus ]

                else if not drawn.controls then
                    [ onClick config.onFocus, on "mousedown" config.onPress ]

                else
                    []
               )
        )
        [ span [ class "gutter" ]
            [ span [ class "position" ] [ text (String.fromInt config.position) ] ]
        , div []
            (viewFollows config texts
                ++ viewHeading config.answer place config.card.kind (linkedPieces config.links texts.question)
                :: viewContent drawn locked texts { config | place = place }
                ++ marks
            )
        ]


{-| The earlier ask a card continues, quoted above its own question. A quote
that names its card is a button that opens that card in its place.
-}
viewFollows : CardConfig msg -> RepeatedTitles.CardTexts -> List (Html msg)
viewFollows config texts =
    case config.card.follows of
        Nothing ->
            []

        Just written ->
            let
                quote : Snapshot.Quote
                quote =
                    { written | question = texts.quoted }
            in
            -- Keyed so the button keeps its node, and with it the focus, when
            -- the earlier card's own quote comes in above it.
            [ Keyed.node "div"
                [ attribute "data-part" "follows", class "follows" ]
                (if quote.card == "" then
                    viewQuoteLines quote

                 else
                    viewQuoteOfCard config quote
                )
            ]


{-| The question and, when there is one, the answer of a quote, as plain text.
-}
viewQuoteLines : Snapshot.Quote -> List ( String, Html msg )
viewQuoteLines quote =
    ( "question", viewFollowsQuestion quote.question ) :: viewFollowsAnswer quote.answer


viewFollowsQuestion : String -> Html msg
viewFollowsQuestion question =
    div [ attribute "data-part" "follows-question" ] [ text question ]


viewFollowsAnswer : String -> List ( String, Html msg )
viewFollowsAnswer answer =
    if answer == "" then
        []

    else
        [ ( "answer", div [ attribute "data-part" "follows-answer" ] [ text answer ] ) ]


viewQuoteOfCard : CardConfig msg -> Snapshot.Quote -> List ( String, Html msg )
viewQuoteOfCard config quote =
    case config.earlier.content of
        EarlierShort ->
            [ viewQuoteButton "false" config.earlier.onPress (List.map Tuple.second (viewQuoteLines quote)) ]

        EarlierLoading ->
            viewQuoteAwaiting config.earlier.onPress quote "Loading"

        EarlierRefused why ->
            viewQuoteAwaiting config.earlier.onPress quote why

        EarlierShown shown ->
            viewEarlierCard config quote shown


viewQuoteButton : String -> msg -> List (Html msg) -> ( String, Html msg )
viewQuoteButton expanded onPress lines =
    ( "button"
    , button [ type_ "button", class "follows-press", attribute "aria-expanded" expanded, onClick onPress ] lines
    )


{-| An open quote with no earlier card to show, and why.
-}
viewQuoteAwaiting : msg -> Snapshot.Quote -> String -> List ( String, Html msg )
viewQuoteAwaiting onPress quote status =
    viewQuoteButton "true" onPress [ viewFollowsQuestion quote.question ]
        :: viewFollowsAnswer quote.answer
        ++ [ ( "status", div [ attribute "data-part" "follows-status" ] [ text status ] ) ]


{-| The whole earlier card, read-only. The answer is the quote's: it marks its
option, or stands below the options when it is none of them.
-}
viewEarlierCard : CardConfig msg -> Snapshot.Quote -> Snapshot.Card -> List ( String, Html msg )
viewEarlierCard config quote shown =
    let
        texts : RepeatedTitles.EarlierTexts
        texts =
            RepeatedTitles.earlier config.links config.above quote.question shown

        ownWords : String
        ownWords =
            if List.member quote.answer shown.options then
                ""

            else
                quote.answer
    in
    viewEarlierQuote (Maybe.map (\earlier -> { earlier | question = texts.quoted }) shown.follows)
        ++ [ viewQuoteButton "true" config.earlier.onPress [ viewFollowsQuestion quote.question ]
           , ( "briefing", div [ attribute "data-part" "follows-briefing" ] [ lazyRichText config.links texts.briefing ] )
           , ( "options", div [ attribute "data-part" "follows-options" ] (List.map (viewEarlierOption config quote.answer) texts.options) )
           ]
        ++ viewFollowsAnswer ownWords
        ++ ( "suggestion"
           , div [ attribute "data-part" "follows-suggestion" ]
                (lazySuggestion config.links texts.recommendation texts.why
                    :: viewWhyRest config.links texts.why
                )
           )
        :: List.indexedMap
            (\index detail -> ( "detail-" ++ String.fromInt index, div [ attribute "data-part" "follows-detail" ] (viewEarlierDetail config detail) ))
            texts.others


viewEarlierQuote : Maybe Snapshot.Quote -> List ( String, Html msg )
viewEarlierQuote follows =
    case follows of
        Nothing ->
            []

        Just quote ->
            [ ( "earlier", Keyed.node "div" [ attribute "data-part" "follows-earlier" ] (viewQuoteLines quote) ) ]


viewEarlierOption : CardConfig msg -> String -> { option : String, words : List String, details : List RepeatedTitles.DetailTexts } -> Html msg
viewEarlierOption config answer shown =
    div
        (attribute "data-part" "follows-option"
            :: (if shown.option == answer then
                    [ attribute "data-state" "answer" ]

                else
                    []
               )
        )
        (div [] (linkedPieces config.links shown.words)
            :: List.map (\detail -> div [] (viewEarlierDetail config detail)) shown.details
        )


viewEarlierDetail : CardConfig msg -> RepeatedTitles.DetailTexts -> List (Html msg)
viewEarlierDetail config detail =
    [ div [ class "detail-title" ] (linkedPieces config.links detail.title)
    , lazyRichText config.links detail.body
    ]


viewContent : Drawn -> Bool -> RepeatedTitles.CardTexts -> CardConfig msg -> List (Html msg)
viewContent drawn locked texts config =
    if drawn.folded then
        viewSetAside

    else
        viewBody drawn locked texts config


{-| Both lines are drawn; the stylesheet shows the one for the owner's device.
-}
viewSetAside : List (Html msg)
viewSetAside =
    [ span [ class "hint" ] [ text "Set aside. Click it to answer or leave it." ]
    , span [ class "hint-touch" ] [ text "Set aside. Tap it to answer or leave it." ]
    ]


{-| What a card shows unfolded, under its question.
-}
viewBody : Drawn -> Bool -> RepeatedTitles.CardTexts -> CardConfig msg -> List (Html msg)
viewBody drawn locked texts config =
    let
        focused : Bool
        focused =
            config.place == Focused
    in
    lazySuggestion config.links texts.recommendation texts.why
        :: viewWhyRest config.links texts.why
        ++ [ div [ class "options" ] (List.indexedMap (viewOption locked config.answer (\option -> [ onPickClick (config.onPick option), keepsCursor config.onButtonDown ]) (linkedPieces config.links) (optionKeyFor focused config.optionKeys) (hasOwnDetails config.card.details) (optionButtonId config.card.id)) texts.options)
           ]
        ++ viewOptionDetails (linkedPieces config.links) (lazyRichText config.links) config.card.id (Maybe.map (RepeatedTitles.optionBox config.links texts) config.optionDetails)
        ++ viewTyped config.onTypedAnswer drawn.typed
        -- An empty text stands in for hidden controls, so Elm does not rebuild the
        -- details below them, which would drop a summary's focus.
        ++ [ if drawn.controls then
                viewActions locked focused config

             else
                text ""
           ]
        ++ List.indexedMap (\index -> viewDetail (linkedPieces config.links) (lazyRichText config.links) (detailId config.card.id index) config.details config.onToggle) texts.details


viewActions : Bool -> Bool -> CardConfig msg -> Html msg
viewActions locked focused config =
    div [ class "actions" ]
        ([ button [ id (parkButtonId config.card.id), onClick config.onPark, keepsCursor config.onButtonDown, disabled locked ] (keycapIf focused Keys.Park ++ [ text "park" ])
         , textarea ([ id ("answer-" ++ config.card.id), rows 1, cols 20, placeholder (answerPlaceholder focused), onInput config.onType, on "focus" (Decode.succeed config.onFieldFocus), on "blur" (Decode.succeed config.onFieldBlur), value (fieldText config), disabled locked ] ++ onPlainEnter config.shift config.onEnter) []
         , button [ id (useButtonId config.card.id), onClick config.onUse, keepsCursor config.onButtonDown, disabled locked ] [ text "Use" ]
         ]
            ++ viewHints config.place (not (List.isEmpty config.card.details))
        )


optionKeyFor : Bool -> List String -> Int -> Maybe String
optionKeyFor focused keys index =
    if focused then
        List.head (List.drop index keys)

    else
        Nothing


answerPlaceholder : Bool -> String
answerPlaceholder focused =
    if focused then
        "Or type an answer (" ++ Maybe.withDefault "" (Keys.keyOf Keys.TypeAnswer) ++ ")"

    else
        "Or type an answer"


viewHints : Place -> Bool -> List (Html msg)
viewHints place hasDetails =
    case place of
        Focused ->
            if hasDetails then
                [ viewHint Keys.Details "details" ]

            else
                []

        Typing _ ->
            [ viewHint Keys.Use "use", viewHint Keys.Leave "leave" ]

        _ ->
            []


stateName : Answer -> String
stateName answer =
    case answer of
        Open ->
            "open"

        Picked _ ->
            "answered, picked"

        Typed _ ->
            "answered, typed"

        Parked ->
            "parked"


placeName : Place -> String
placeName place =
    case place of
        NoPlace ->
            "none"

        Focused ->
            "focused"

        Typing _ ->
            "typing"

        StartHere ->
            "start here"

        Held _ live ->
            placeName live


fieldText : { a | place : Place, typed : String } -> String
fieldText config =
    case config.place of
        Typing text_ ->
            text_

        _ ->
            config.typed


viewPlaceTag : Place -> List (Html msg)
viewPlaceTag place =
    case place of
        Typing _ ->
            [ viewTag "Typing" ]

        StartHere ->
            [ viewTag "Start here" ]

        _ ->
            []


viewTag : String -> Html msg
viewTag label =
    span [ attribute "data-part" "tag", class "tag" ] [ text label ]


viewHeading : Answer -> Place -> String -> List (Html msg) -> Html msg
viewHeading answer place kind question =
    case answer of
        Open ->
            viewHeadingRow "question" kind question (viewPlaceTag place)

        Picked _ ->
            viewHeadingRow "question" kind question [ viewAnswered ]

        Typed _ ->
            viewHeadingRow "question" kind question [ viewAnswered ]

        Parked ->
            viewHeadingRow "question question-parked" kind question [ viewTag "parked" ]


viewHeadingRow : String -> String -> List (Html msg) -> List (Html msg) -> Html msg
viewHeadingRow classes kind question after =
    div [] (viewQuestion classes question :: viewKindTag kind ++ after)


{-| The kind of work a card's ask came from, as written; none for a card of no kind.
-}
viewKindTag : String -> List (Html msg)
viewKindTag kind =
    if kind == "" then
        []

    else
        [ span [ attribute "data-part" "tag", class "tag kind-tag" ] [ text kind ] ]


viewQuestion : String -> List (Html msg) -> Html msg
viewQuestion classes question =
    span [ attribute "data-part" "question", class classes ] question


viewAnswered : Html msg
viewAnswered =
    span [ class "answered-label" ] [ text "Answered" ]


hasOwnDetails : List Snapshot.Detail -> String -> Bool
hasOwnDetails allDetails option =
    List.any (\d -> d.option == Just option) allDetails


viewOption : Bool -> Answer -> (String -> List (Attribute msg)) -> (List String -> List (Html msg)) -> (Int -> Maybe String) -> (String -> Bool) -> (Int -> String) -> Int -> ( String, List String ) -> Html msg
viewOption locked answer pressOn linked keyAt ownDetails buttonId index ( option, words ) =
    let
        keys : List (Html a)
        keys =
            case keyAt index of
                Just letter ->
                    if ownDetails option then
                        keycap letter :: keycapOf (Keys.OptionDetails index)

                    else
                        [ keycap letter ]

                Nothing ->
                    []

        label : List String
        label =
            if index == 0 then
                suffixed " (suggested)" words

            else
                words
    in
    case answer of
        Picked picked ->
            if option == picked then
                button (id (buttonId index) :: class "option option-picked" :: disabled locked :: pressOn option) (keys ++ linked (suffixed " ✓" label))

            else
                button (id (buttonId index) :: class "option option-dimmed" :: disabled locked :: pressOn option) (keys ++ linked label)

        _ ->
            button (id (buttonId index) :: class "option" :: disabled locked :: pressOn option) (keys ++ linked label)


{-| The pieces with the mark docket adds at the end of the last one.
-}
suffixed : String -> List String -> List String
suffixed mark pieces =
    case List.reverse pieces of
        last :: before ->
            List.reverse ((last ++ mark) :: before)

        [] ->
            [ mark ]


{-| The click goes no further, so a card that takes clicks does not pull the
focus back from the card the pick moves on to.
-}
onPickClick : msg -> Attribute msg
onPickClick picked =
    custom "click" (Decode.succeed { message = picked, stopPropagation = True, preventDefault = False })


{-| Keeps the cursor in the box it is in until the click. A mousedown would take
it out, and the redraw after that moves the button from under the mouse, so the
release would miss it and the browser would send no click. The mousedown goes on
to the card.
-}
keepsCursor : msg -> Attribute msg
keepsCursor onButtonDown =
    preventDefaultOn "mousedown" (Decode.succeed ( onButtonDown, True ))


viewTyped : msg -> Maybe String -> List (Html msg)
viewTyped onTypedAnswer typedAnswer =
    case typedAnswer of
        Just typed ->
            [ div [ class "typed-answer", onClick onTypedAnswer ] [ span [ class "typed-answer-name" ] [ text "Typed" ], text (" " ++ typed ++ " ✓") ] ]

        Nothing ->
            []


{-| The element id of the detail at this place, counted from 0, in the details
of the card with this id.
-}
detailId : String -> Int -> String
detailId cardId index =
    "detail-" ++ cardId ++ "-" ++ String.fromInt index


{-| The element id of the option details box of the card with this id.
-}
optionDetailsId : String -> String
optionDetailsId cardId =
    "option-details-" ++ cardId


viewOptionDetails : (List String -> List (Html msg)) -> (RichText.Doc -> Html msg) -> String -> Maybe RepeatedTitles.Box -> List (Html msg)
viewOptionDetails linked rich cardId shown =
    case shown of
        Just box ->
            [ div [ id (optionDetailsId cardId), attribute "data-piece" "option-details", class "option-details" ]
                (h3 [] [ text box.heading ]
                    :: List.map (\d -> div [] [ div [ class "detail-title" ] (linked d.title), rich d.body ]) box.details
                )
            ]

        Nothing ->
            []


viewDetail : (List String -> List (Html msg)) -> (RichText.Doc -> Html msg) -> String -> (String -> Bool) -> (String -> Bool -> msg) -> RepeatedTitles.DetailTexts -> Html msg
viewDetail linked rich elementId isOpen onToggle shown =
    details
        (id elementId
            :: openAttributes (isOpen shown.detail.title)
            ++ [ on "toggle" (Decode.map (onToggle shown.detail.title) toggledOpen) ]
        )
        [ summary [] (linked shown.title)
        , rich shown.body
        ]


{-| The labelled recommendation and the why's first paragraph, drawn lazily like
`lazyRichText`.
-}
lazySuggestion : Links msg -> List String -> RichText.Doc -> Html msg
lazySuggestion links recommendation whyDoc =
    -- One String, as a list made at each draw would defeat the laziness.
    Html.map (fromLinkEvent links) (lazySuggestionEvents (String.join pieceEnd recommendation) whyDoc links.prefixes links.project)


pieceEnd : String
pieceEnd =
    "\u{0000}"


lazySuggestionEvents : String -> RichText.Doc -> List String -> String -> Html LinkEvent
lazySuggestionEvents =
    Html.Lazy.lazy4 (\recommendation whyDoc prefixes project -> suggestionEvents recommendation whyDoc prefixes project)


{-| What of the why is not on the suggestion line, drawn lazily; nothing when
the line holds all of it.
-}
viewWhyRest : Links msg -> RichText.Doc -> List (Html msg)
viewWhyRest links whyDoc =
    if List.isEmpty (Tuple.second (splitWhy whyDoc)) then
        []

    else
        [ Html.map (fromLinkEvent links) (lazyWhyRestEvents whyDoc links.prefixes links.project) ]


lazyWhyRestEvents : RichText.Doc -> List String -> String -> Html LinkEvent
lazyWhyRestEvents =
    Html.Lazy.lazy3 (\whyDoc prefixes project -> whyRestEvents whyDoc prefixes project)


{-| The inlines of the why's first block when it is a paragraph, and the blocks
that go below the suggestion line.
-}
splitWhy : RichText.Doc -> ( Maybe (List Inline), RichText.Doc )
splitWhy whyDoc =
    case whyDoc of
        (Paragraph inlines) :: rest ->
            ( Just inlines, rest )

        _ ->
            ( Nothing, whyDoc )


suggestionEvents : String -> RichText.Doc -> List String -> String -> Html LinkEvent
suggestionEvents recommendation whyDoc prefixes project =
    let
        links : Links LinkEvent
        links =
            eventLinks prefixes project

        why : List (Html LinkEvent)
        why =
            case Tuple.first (splitWhy whyDoc) of
                Just inlines ->
                    text " " :: viewInlines links inlines

                Nothing ->
                    []
    in
    div [ class "why", attribute "data-part" "suggestion" ]
        (strong [] (text "Suggested: " :: linkedPieces links (String.split pieceEnd recommendation)) :: why)


whyRestEvents : RichText.Doc -> List String -> String -> Html LinkEvent
whyRestEvents whyDoc prefixes project =
    div [ class "why" ] [ richTextEvents (Tuple.second (splitWhy whyDoc)) prefixes project ]
