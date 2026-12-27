module Piece exposing (Activity(..), Anchor, Answer(..), BeadContent(..), BeadMarks, BeadTick, BeadTitle(..), CardConfig, Drawn, Earlier(..), FileContent(..), FirstPrompt, LastMessages, Links, Mark(..), Naming, Notifying(..), Place(..), Remove, ReportLine, ShiftKey, Source, StackConfig, WorkSessionConfig, backlogProject, bar, beadPanel, beadTitle, board, buttonIds, card, detailId, drawnAs, feed, feedEntry, fileLines, filePanel, findField, flaggedWorkSession, identifiedWorkSession, keyList, keycap, keysHint, lanes, lostThread, masthead, messageBox, nameTooLong, noAgents, notedCard, nothingFound, notice, notifyingMasthead, optionDetailsId, reloadBar, removableStack, removedLine, renamableWorkSession, reportBox, reportButton, reportList, reportsButton, richText, schedulerSwitch, selectionButton, send, sessionMessage, stack, startBox, startButton, startedStack, syncLine, tabs, threadlessKeyList, unit, unsentReports, viewClose, viewRemove, work, workIdle, workProject, workSession, workSummary)

import Backlog
import Bead exposing (Bead)
import Board
import Connection
import Html exposing (Attribute, Html, a, article, blockquote, br, button, code, details, div, em, fieldset, h1, h2, h3, hr, img, input, label, legend, li, nav, ol, p, pre, s, section, span, strong, summary, table, tbody, td, text, textarea, th, thead, tr, ul)
import Html.Attributes exposing (attribute, checked, class, cols, disabled, href, id, multiple, name, placeholder, rel, rows, src, start, style, tabindex, target, title, type_, value)
import Html.Events exposing (custom, on, onClick, onInput, preventDefaultOn, stopPropagationOn)
import Html.Keyed as Keyed
import Html.Lazy
import Json.Decode as Decode exposing (Decoder)
import Keys
import Linkify exposing (Segment(..))
import Outbox
import Progress
import Repeats
import RichText exposing (Align(..), Block(..), Inline(..), LinkKind(..))
import Set exposing (Set)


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
it shows park, its field and Use, and the text of its Typed chip, if it has one.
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
buttonIds : Board.Card -> List String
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


{-| What a text box is told of the Shift key on a phone: whether it was pressed
since the box's text last changed, whether it is held down, and what to send when
it goes down and when it is let go.
-}
type alias ShiftKey msg =
    { pressed : Bool
    , held : Bool
    , onPress : msg
    , onRelease : msg
    }


{-| What the quote above a card's question shows: only itself, or the earlier
card it quotes, on its way, here or refused.
-}
type Earlier
    = EarlierShort
    | EarlierLoading
    | EarlierShown Board.Card
    | EarlierRefused String


{-| What one card is drawn from.
-}
type alias CardConfig msg =
    { position : Int
    , card : Board.Card
    , answer : Answer
    , place : Place
    , details : String -> Bool
    , optionDetails : Maybe String
    , onPick : String -> msg
    , onPark : msg
    , onType : String -> msg
    , onUse : msg
    , onEnter : msg
    , onToggle : String -> Bool -> msg
    , onFocus : msg
    , onChip : msg
    , onFieldFocus : msg
    , onFieldBlur : msg
    , shift : Maybe (ShiftKey msg) -- Nothing on a computer
    , optionKeys : List String
    , typed : String
    , prefixes : List String
    , onBead : String -> msg
    , onBeadHover : String -> Anchor -> msg
    , onBeadLeave : msg
    , project : String
    , onFile : String -> Maybe Int -> msg
    , onPress : Decoder msg
    , earlier : { content : Earlier, onPress : msg }
    , above : Repeats.Above -- what stands above the card
    }


{-| One card, drawn from the state and the messages it is given, never the model.
`details` says whether a detail, by its title, is shown open.
`optionDetails` is the option whose details show in a box under the options.
A parked card the owner is not on folds to its question, and a click on it sends
`onFocus`. An answered card shows park, its field and Use only while the owner is
on it, and without them a click on it sends `onFocus` too.
A click on the chip of a typed answer sends `onChip` and goes on to the card.
While its controls are hidden it also sends what `onPress` decodes from its own
mousedown, as the press can change which cards are drawn with them.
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


unsentLabel : Bool -> String
unsentLabel sending =
    if sending then
        "Sending"

    else
        "Not sent yet"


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

        texts : Repeats.CardTexts
        texts =
            Repeats.card config config.above config.card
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
                ++ viewHeading config.answer place config.card.kind (linkedPieces config texts.question)
                :: viewContent drawn locked texts { config | place = place }
                ++ marks
            )
        ]


{-| The earlier ask a card continues, quoted above its own question. A quote
that names its card is a button that opens that card in its place.
-}
viewFollows : CardConfig msg -> Repeats.CardTexts -> List (Html msg)
viewFollows config texts =
    case config.card.follows of
        Nothing ->
            []

        Just written ->
            let
                quote : Board.Quote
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
viewQuoteLines : Board.Quote -> List ( String, Html msg )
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


viewQuoteOfCard : CardConfig msg -> Board.Quote -> List ( String, Html msg )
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
viewQuoteAwaiting : msg -> Board.Quote -> String -> List ( String, Html msg )
viewQuoteAwaiting onPress quote status =
    viewQuoteButton "true" onPress [ viewFollowsQuestion quote.question ]
        :: viewFollowsAnswer quote.answer
        ++ [ ( "status", div [ attribute "data-part" "follows-status" ] [ text status ] ) ]


{-| The whole earlier card, read-only. The answer is the quote's: it marks its
option, or stands below the options when it is none of them.
-}
viewEarlierCard : CardConfig msg -> Board.Quote -> Board.Card -> List ( String, Html msg )
viewEarlierCard config quote shown =
    let
        texts : Repeats.EarlierTexts
        texts =
            Repeats.earlier config config.above quote.question shown

        ownWords : String
        ownWords =
            if List.member quote.answer shown.options then
                ""

            else
                quote.answer
    in
    viewEarlierQuote (Maybe.map (\earlier -> { earlier | question = texts.quoted }) shown.follows)
        ++ [ viewQuoteButton "true" config.earlier.onPress [ viewFollowsQuestion quote.question ]
           , ( "briefing", div [ attribute "data-part" "follows-briefing" ] [ lazyRichText (linksOf config) texts.briefing ] )
           , ( "options", div [ attribute "data-part" "follows-options" ] (List.map (viewEarlierOption config quote.answer) texts.options) )
           ]
        ++ viewFollowsAnswer ownWords
        ++ ( "suggestion"
           , div [ attribute "data-part" "follows-suggestion" ]
                (lazySuggestion (linksOf config) texts.recommendation texts.why
                    :: viewWhyRest (linksOf config) texts.why
                )
           )
        :: List.indexedMap
            (\index detail -> ( "detail-" ++ String.fromInt index, div [ attribute "data-part" "follows-detail" ] (viewEarlierDetail config detail) ))
            texts.others


viewEarlierQuote : Maybe Board.Quote -> List ( String, Html msg )
viewEarlierQuote follows =
    case follows of
        Nothing ->
            []

        Just quote ->
            [ ( "earlier", Keyed.node "div" [ attribute "data-part" "follows-earlier" ] (viewQuoteLines quote) ) ]


viewEarlierOption : CardConfig msg -> String -> { option : String, words : List String, details : List Repeats.DetailTexts } -> Html msg
viewEarlierOption config answer shown =
    div
        (attribute "data-part" "follows-option"
            :: (if shown.option == answer then
                    [ attribute "data-state" "answer" ]

                else
                    []
               )
        )
        (div [] (linkedPieces config shown.words)
            :: List.map (\detail -> div [] (viewEarlierDetail config detail)) shown.details
        )


viewEarlierDetail : CardConfig msg -> Repeats.DetailTexts -> List (Html msg)
viewEarlierDetail config detail =
    [ div [ class "detail-title" ] (linkedPieces config detail.title)
    , lazyRichText (linksOf config) detail.body
    ]


viewContent : Drawn -> Bool -> Repeats.CardTexts -> CardConfig msg -> List (Html msg)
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
viewBody : Drawn -> Bool -> Repeats.CardTexts -> CardConfig msg -> List (Html msg)
viewBody drawn locked texts config =
    let
        focused : Bool
        focused =
            config.place == Focused
    in
    lazySuggestion (linksOf config) texts.recommendation texts.why
        :: viewWhyRest (linksOf config) texts.why
        ++ [ div [ class "options" ] (List.indexedMap (viewOption locked config.answer config.onPick (linkedPieces config) (optionKeyFor focused config.optionKeys) (hasOwnDetails config.card.details) (optionButtonId config.card.id)) texts.options)
           ]
        ++ viewOptionDetails (linkedPieces config) (lazyRichText (linksOf config)) config.card.id (Maybe.map (Repeats.optionBox config texts) config.optionDetails)
        ++ viewTyped config.onChip drawn.typed
        -- An empty text stands in for hidden controls, so Elm does not rebuild the
        -- details below them, which would drop a summary's focus.
        ++ [ if drawn.controls then
                viewActions locked focused config

             else
                text ""
           ]
        ++ List.indexedMap (\index -> viewDetail (linkedPieces config) (lazyRichText (linksOf config)) (detailId config.card.id index) config.details config.onToggle) texts.details


viewActions : Bool -> Bool -> CardConfig msg -> Html msg
viewActions locked focused config =
    div [ class "actions" ]
        ([ button [ id (parkButtonId config.card.id), onClick config.onPark, disabled locked ] (keycapIf focused Keys.Park ++ [ text "park" ])
         , textarea ([ id ("answer-" ++ config.card.id), rows 1, cols 20, placeholder (answerPlaceholder focused), onInput config.onType, on "focus" (Decode.succeed config.onFieldFocus), on "blur" (Decode.succeed config.onFieldBlur), value (fieldText config), disabled locked ] ++ onPlainEnter config.shift config.onEnter) []
         , button [ id (useButtonId config.card.id), onClick config.onUse, disabled locked ] [ text "Use" ]
         ]
            ++ viewHints config.place (not (List.isEmpty config.card.details))
        )


{-| A key drawn as a keycap, for the keys that work where the owner is.
-}
keycap : String -> Html msg
keycap label =
    span
        [ class "k"
        , attribute "data-piece" "keycap"
        , attribute "data-state" "default"
        , attribute "aria-hidden" "true"
        ]
        [ text label ]


keycapIf : Bool -> Keys.Action -> List (Html msg)
keycapIf shown action =
    if shown then
        keycapOf action

    else
        []


{-| The keycap of the key that does the action; none when no key does.
-}
keycapOf : Keys.Action -> List (Html msg)
keycapOf action =
    Keys.keyOf action |> Maybe.map (\key -> [ keycap key ]) |> Maybe.withDefault []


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


viewHint : Keys.Action -> String -> Html msg
viewHint action meaning =
    span [ attribute "data-part" "hint", class "hint" ] (keycapOf action ++ [ text meaning ])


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


hasOwnDetails : List Board.Detail -> String -> Bool
hasOwnDetails allDetails option =
    List.any (\d -> d.option == Just option) allDetails


viewOption : Bool -> Answer -> (String -> msg) -> (List String -> List (Html msg)) -> (Int -> Maybe String) -> (String -> Bool) -> (Int -> String) -> Int -> ( String, List String ) -> Html msg
viewOption locked answer onPick linked keyAt ownDetails buttonId index ( option, words ) =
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
                button [ id (buttonId index), class "option option-picked", onPickClick (onPick option), disabled locked ] (keys ++ linked (suffixed " ✓" label))

            else
                button [ id (buttonId index), class "option option-dimmed", onPickClick (onPick option), disabled locked ] (keys ++ linked label)

        _ ->
            button [ id (buttonId index), class "option", onPickClick (onPick option), disabled locked ] (keys ++ linked label)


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


viewTyped : msg -> Maybe String -> List (Html msg)
viewTyped onChip chip =
    case chip of
        Just typed ->
            [ div [ class "chip-typed", onClick onChip ] [ span [ class "chip-name" ] [ text "Typed" ], text (" " ++ typed ++ " ✓") ] ]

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


viewOptionDetails : (List String -> List (Html msg)) -> (RichText.Doc -> Html msg) -> String -> Maybe Repeats.Box -> List (Html msg)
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


viewDetail : (List String -> List (Html msg)) -> (RichText.Doc -> Html msg) -> String -> (String -> Bool) -> (String -> Bool -> msg) -> Repeats.DetailTexts -> Html msg
viewDetail linked rich elementId isOpen onToggle shown =
    details
        (id elementId
            :: openAttributes (isOpen shown.detail.title)
            ++ [ on "toggle" (Decode.map (onToggle shown.detail.title) toggledOpen) ]
        )
        [ summary [] (linked shown.title)
        , rich shown.body
        ]


openAttributes : Bool -> List (Attribute msg)
openAttributes open =
    if open then
        [ attribute "open" "" ]

    else
        []


{-| Whether the details a toggle event comes from is now open.
-}
toggledOpen : Decoder Bool
toggledOpen =
    Decode.at [ "target", "open" ] Decode.bool


{-| Whether a stack is the one the owner is working in.
-}
type Activity
    = Inactive
    | Active
    | ActiveTyping
    | StartingHere


{-| The button that sends a stack's answers, disabled while none are answered.
While `sending` holds the number of answers on their way it is disabled and
shows a spinner. `refused` is why the last send was not taken, shown below it.
-}
send : { answered : Int, sending : Maybe Int, refused : Maybe String, onSend : msg } -> Html msg
send config =
    viewSend False config


viewSend : Bool -> { answered : Int, sending : Maybe Int, refused : Maybe String, onSend : msg } -> Html msg
viewSend keyed config =
    let
        ( state, spinner, label ) =
            case config.sending of
                Just count ->
                    ( "sending", [ span [ class "spinner" ] [] ], sendingLabel count )

                Nothing ->
                    if config.answered > 0 then
                        ( "with answers", [], sendLabel config.answered )

                    else
                        ( "nothing answered", [], sendLabel config.answered )
    in
    div
        [ class "send"
        , attribute "data-piece" "send"
        , attribute "data-state" state
        ]
        (button [ disabled (state /= "with answers"), onClick config.onSend ] (spinner ++ keycapIf keyed Keys.Send ++ [ text label ])
            :: (config.refused
                    |> Maybe.map (\why -> [ div [ attribute "data-part" "refused", class "refused" ] [ text ("Not sent: " ++ why) ] ])
                    |> Maybe.withDefault []
               )
        )


sendLabel : Int -> String
sendLabel answered =
    if answered == 1 then
        "Send 1 answer"

    else
        "Send " ++ String.fromInt answered ++ " answers"


sendingLabel : Int -> String
sendingLabel count =
    if count == 1 then
        "Sending 1 answer…"

    else
        "Sending " ++ String.fromInt count ++ " answers…"


{-| One session's stack: its header, the flag when it is waiting, each source
with its line, the folded rest of its briefing and its cards, and its send
button.
-}
stack : StackConfig msg -> Html msg
stack config =
    stackUnder [] (unnamed config.session) Nothing [] config


{-| What a session's stack or Work line shows of its name: the name; with
`onRename`, the Rename button; with `box`, the box in the name's place; that the
page has yet to send a new name; and why docket refused one, with what was typed.
-}
type alias Naming msg =
    { name : String
    , onRename : Maybe msg
    , box : Maybe { text : String, onType : String -> msg, onSave : msg, onCancel : msg, shift : Maybe (ShiftKey msg) }
    , unsent : Bool
    , refused : Maybe { why : String, typed : String }
    }


{-| A name with nothing to do with renaming.
-}
unnamed : String -> Naming msg
unnamed name =
    { name = name, onRename = Nothing, box = Nothing, unsent = False, refused = Nothing }


{-| Whether the name, without the white space around it, is over 100 code points.
-}
nameTooLong : String -> Bool
nameTooLong name =
    List.length (String.toList (String.trim name)) > 100


{-| The given element of the name, or the box in its place, then the marks. The
box stays first, so that the marks coming and going leave it the cursor.
-}
nameParts : Html msg -> Naming msg -> List (Html msg)
nameParts element naming =
    Maybe.withDefault element (Maybe.map (nameBox naming.name) naming.box)
        :: List.filterMap identity
            [ if naming.unsent then
                Just (span [ attribute "data-part" "unsent", class "unsent" ] [ text (unsentLabel False) ])

              else
                Nothing
            , Maybe.map
                (\refused ->
                    div [ attribute "data-part" "rename-refused", class "refused" ]
                        [ div [] [ text ("Not renamed: " ++ refused.why) ]
                        , div [] [ text ("Name typed: " ++ refused.typed) ]
                        ]
                )
                naming.refused
            ]


{-| The Rename button; none while the box is open.
-}
renameButton : Naming msg -> List (Html msg)
renameButton naming =
    case ( naming.onRename, naming.box ) of
        ( Just onRename, Nothing ) ->
            [ button
                [ attribute "data-part" "rename-button"
                , type_ "button"
                , attribute "aria-label" ("Rename " ++ naming.name)
                , onClick onRename
                ]
                [ text "Rename" ]
            ]

        _ ->
            []


{-| The one-line box a new name is typed in, with Save and Cancel. Enter saves,
as onPlainEnter has it, and Esc cancels.
-}
nameBox : String -> { text : String, onType : String -> msg, onSave : msg, onCancel : msg, shift : Maybe (ShiftKey msg) } -> Html msg
nameBox name box =
    div [ attribute "data-part" "rename-box" ]
        ([ input
            ([ id "rename-box-field"
             , attribute "aria-label" ("New name for " ++ name)
             , attribute "autocomplete" "off"
             , value box.text
             , onInput box.onType
             ]
                ++ onEnterOrEsc box.shift box.onSave box.onCancel
            )
            []
         , button [ attribute "data-part" "save", type_ "button", onClick box.onSave ] [ text "Save" ]
         , button [ attribute "data-part" "cancel", type_ "button", onClick box.onCancel ] [ text "Cancel" ]
         ]
            ++ (if nameTooLong box.text then
                    [ span [ attribute "data-part" "rename-limit" ] [ text "at most 100 characters" ] ]

                else
                    []
               )
        )


{-| What a stack says of a session that is over: that it ended, or what
replaced it. `follow` holds the message of a press on the successor's name, and
Nothing when there is no stack to follow to.
-}
type Mark msg
    = Ended
    | ReplacedBy { successor : String, follow : Maybe msg }


{-| The owner's last message and an idle session's last response, each when there
is one, with whether it is open and the message of its fold.
-}
type alias LastMessages msg =
    { lastPrompt : Maybe String
    , promptOpen : Bool
    , onTogglePrompt : Bool -> msg
    , response : RichText.Doc
    , responseOpen : Bool
    , onToggleResponse : Bool -> msg
    }


{-| A stack headed by what it calls its session, with its mark, when it has one,
ahead of its sources and, under its
send button, the button that asks to remove it.
-}
removableStack : Naming msg -> Maybe (Mark msg) -> Remove msg -> StackConfig msg -> Html msg
removableStack naming mark remove config =
    stackUnder [] naming mark [ ( "remove", viewRemove naming.name remove ) ] config


{-| What a session's stack or Work line shows of removing the session: whether it
asks, and the messages of the press and of the answers.
-}
type alias Remove msg =
    { asking : Bool
    , onRemove : msg
    , onYes : msg
    , onNo : msg
    }


{-| The first prompt of a session docket started, whether it is open, and the
message of opening or folding it.
-}
type alias FirstPrompt msg =
    { text : String
    , open : Bool
    , onToggle : Bool -> msg
    }


{-| The stack of a session docket started: under its heading it says so, or that
the scheduler started it for `scheduledFor` when that names a bead, and shows
the first prompt, folded as `messageEvents` folds, with the blank lines around
it left out. A land note, when there is one, stands beside the words
that docket started it; without one, "landing" stands there while the session
is landing. What it calls its session, its mark and what is under its send
button are as removableStack has them.
-}
startedStack : FirstPrompt msg -> Maybe String -> Bool -> Maybe String -> Naming msg -> Maybe (Mark msg) -> Remove msg -> StackConfig msg -> Html msg
startedStack prompt scheduledFor landing landNote naming mark remove config =
    let
        startedBy : String
        startedBy =
            case scheduledFor of
                Just bead ->
                    "started by the scheduler for " ++ bead

                Nothing ->
                    "started by docket"

        label : Maybe String
        label =
            Board.landingNote { landing = landing, landNote = landNote }
    in
    stackUnder
        [ ( "started"
          , div [ attribute "data-part" "started" ]
                (div [ attribute "data-part" "started-label" ] [ text startedBy ]
                    :: (label |> Maybe.map (\shown -> [ div [ attribute "data-part" "landing" ] [ text shown ] ]) |> Maybe.withDefault [])
                    ++ [ Html.map (fromFoldEvent (linksOf config) prompt.onToggle)
                            (lazyFirstPromptEvents prompt.open prompt.text)
                       ]
                )
          )
        ]
        naming
        mark
        [ ( "remove", viewRemove naming.name remove ) ]
        config


{-| What closing a session's tab shows under its Work line: the button, when
`close.onClose` holds its message, the mark of a close not yet sent and why the
last one was not applied. Always three parts, keyed "close", "unsent" and
"refused", with an empty node for one not shown.
-}
viewClose : { onClose : Maybe msg, unsent : Bool, refused : Maybe String } -> List ( String, Html msg )
viewClose close =
    let
        slot : String -> Maybe (Html msg) -> ( String, Html msg )
        slot key part =
            ( key, Maybe.withDefault (text "") part )
    in
    [ slot "close" (Maybe.map (\onClose -> button [ attribute "data-part" "close", onClick onClose ] [ text "Close tab" ]) close.onClose)
    , slot "unsent"
        (if close.unsent then
            Just (div [ attribute "data-part" "unsent", class "unsent" ] [ text (unsentLabel False) ])

         else
            Nothing
        )
    , slot "refused" (Maybe.map (\why -> div [ attribute "data-part" "refused", class "refused" ] [ text ("Not applied: " ++ why) ]) close.refused)
    ]


type alias StackConfig msg =
    { session : String
    , activity : Activity
    , sources : List ( String, Maybe (Source msg) )
    , answered : Int
    , total : Int
    , sending : Maybe Int
    , refused : Maybe String
    , onSend : msg
    , prefixes : List String
    , onBead : String -> msg
    , onBeadHover : String -> Anchor -> msg
    , onBeadLeave : msg
    , onToggleBriefing : String -> Bool -> msg
    , project : String
    , onFile : String -> Maybe Int -> msg
    , waiting : Maybe Board.Waiting
    , waitingOpen : Bool
    , onToggleWaiting : Bool -> msg
    }


{-| The stack's heading, with what renaming adds beside or in place of it.
-}
stackName : Activity -> Naming msg -> Html msg
stackName activity naming =
    let
        title : Html msg
        title =
            h3 []
                (span [ attribute "data-part" "session" ] [ text naming.name ]
                    :: viewActiveLabel activity
                )
    in
    case nameParts title naming ++ renameButton naming of
        [ _ ] ->
            if naming.box == Nothing then
                title

            else
                div [ class "shead-name" ] (nameParts title naming)

        parts ->
            div [ class "shead-name" ] parts


stackUnder : List ( String, Html msg ) -> Naming msg -> Maybe (Mark msg) -> List ( String, Html msg ) -> StackConfig msg -> Html msg
stackUnder heading naming mark foot config =
    -- Keyed, and a source that left or a flag or mark not shown stays as an empty node:
    -- Elm's keyed diff moves what follows two neighbours that go at once, which
    -- blurs the field typed in. The prefix keeps a source's key apart from
    -- "head", "started", "waiting", "mark", "send" and "remove".
    Keyed.node "section"
        [ class "stack"
        , id ("stack-" ++ config.session)
        , attribute "data-piece" "stack"
        , attribute "data-state" (activityName config.activity)
        ]
        (( "head"
         , div [ class "shead" ]
            [ stackName config.activity naming
            , viewCount { answered = config.answered, total = config.total }
            ]
         )
            :: heading
            ++ viewFlag config
            :: ( "mark", viewMark mark )
            :: List.map (viewSourceSlot (linksOf config) config.onToggleBriefing) config.sources
            ++ [ ( "send", viewSend (config.activity == Active) { answered = config.answered, sending = config.sending, refused = config.refused, onSend = config.onSend } ) ]
            ++ foot
        )


viewMark : Maybe (Mark msg) -> Html msg
viewMark mark =
    let
        marked : List (Html msg) -> Html msg
        marked =
            div [ attribute "data-part" "session-mark" ]
    in
    case mark of
        Nothing ->
            text ""

        Just Ended ->
            marked [ text "ended" ]

        Just (ReplacedBy { successor, follow }) ->
            case follow of
                Just onFollow ->
                    marked
                        [ text "replaced by "
                        , button [ attribute "data-part" "successor", onClick onFollow ] [ text successor ]
                        ]

                Nothing ->
                    marked [ text ("replaced by " ++ successor) ]


{-| The button that asks to remove the session, on its stack or under its Work
line, or, while it asks, the question with its answers.
-}
viewRemove : String -> Remove msg -> Html msg
viewRemove name remove =
    if remove.asking then
        div [ attribute "data-part" "remove-question" ]
            [ span [] [ text ("Remove " ++ name ++ " from the docket?") ]
            , button [ onClick remove.onYes ] [ text "Yes" ]
            , button [ onClick remove.onNo ] [ text "No" ]
            ]

    else
        button [ attribute "data-part" "remove", onClick remove.onRemove ] [ text "Remove" ]


{-| The line that says a session was removed, in the place of its stack or under
its Work line, with the mark of a remove not yet taken or why it was refused.
-}
removedLine : { name : String, unsent : Bool, refused : Maybe String } -> Html msg
removedLine removal =
    div [ attribute "data-part" "removed" ]
        (List.filterMap identity
            [ Just (div [] [ text ("Removed " ++ removal.name) ])
            , if removal.unsent then
                Just (div [ attribute "data-part" "unsent", class "unsent" ] [ text (unsentLabel False) ])

              else
                Nothing
            , Maybe.map (\why -> div [ attribute "data-part" "refused", class "refused" ] [ text ("Not sent: " ++ why) ]) removal.refused
            ]
        )


{-| The flag of a waiting session under the "waiting" key in the stack; an empty
node when it is not waiting.
-}
viewFlag : StackConfig msg -> ( String, Html msg )
viewFlag config =
    ( "waiting"
    , case config.waiting of
        Just waiting ->
            lazyWaiting (linksOf config) config.onToggleWaiting config.waitingOpen waiting

        Nothing ->
            text ""
    )


{-| What stands under the Work line of an idle session: the owner's last message
and the session's last response, folded; an empty node for one there is not.
-}
workIdle : Links msg -> LastMessages msg -> Html msg
workIdle links last =
    div [ class "last-messages" ]
        [ case last.lastPrompt of
            Just prompt ->
                Html.map (fromFoldEvent links last.onTogglePrompt)
                    (lazyPromptEvents last.promptOpen prompt)

            Nothing ->
                text ""
        , Html.map (fromFoldEvent links last.onToggleResponse)
            (lazyResponseEvents last.responseOpen last.response links.prefixes links.project)
        ]


lazyPromptEvents : Bool -> String -> Html FoldEvent
lazyPromptEvents =
    Html.Lazy.lazy2 (\open prompt -> promptEvents open prompt)


{-| The owner's message, as plain text with its line breaks.
-}
promptEvents : Bool -> String -> Html FoldEvent
promptEvents open prompt =
    messageEvents
        { part = "last-prompt"
        , label = Just "You:"
        , openSummary = Nothing
        , open = open
        , doc = RichText.fromText prompt
        , viewLine = List.map plainText
        , whole = span [ class "said" ] [ text prompt ]
        }


lazyFirstPromptEvents : Bool -> String -> Html FoldEvent
lazyFirstPromptEvents =
    Html.Lazy.lazy2 (\open prompt -> firstPromptEvents open prompt)


{-| A session's first prompt, as `promptEvents` shows a message, but with no
label, and reading "Fold" in place of its first line while open.
-}
firstPromptEvents : Bool -> String -> Html FoldEvent
firstPromptEvents open prompt =
    let
        shown : String
        shown =
            trimBlankLines prompt
    in
    messageEvents
        { part = "first-prompt"
        , label = Nothing
        , openSummary = Just "Fold"
        , open = open
        , doc = RichText.fromText shown
        , viewLine = List.map plainText
        , whole = span [ class "said" ] [ text shown ]
        }


{-| The text without the blank lines before its first and after its last line
with words.
-}
trimBlankLines : String -> String
trimBlankLines prompt =
    let
        dropBlank : List String -> List String
        dropBlank lines =
            case lines of
                line :: rest ->
                    if String.trim line == "" then
                        dropBlank rest

                    else
                        lines

                [] ->
                    []
    in
    String.lines prompt
        |> dropBlank
        |> List.reverse
        |> dropBlank
        |> List.reverse
        |> String.join "\n"


{-| The text of an inline of a tree made by RichText.fromText, or cut from one.
-}
plainText : Inline -> Html msg
plainText inline =
    case inline of
        Text words ->
            text words

        _ ->
            text ""


lazyResponseEvents : Bool -> RichText.Doc -> List String -> String -> Html FoldEvent
lazyResponseEvents =
    Html.Lazy.lazy4 (\open response prefixes project -> responseEvents open response prefixes project)


responseEvents : Bool -> RichText.Doc -> List String -> String -> Html FoldEvent
responseEvents open response prefixes project =
    let
        links : Links LinkEvent
        links =
            eventLinks prefixes project
    in
    messageEvents
        { part = "last-response"
        , label = Just "Session:"
        , openSummary = Nothing
        , open = open
        , doc = response
        , viewLine = viewInlines links >> List.map (Html.map Followed)
        , whole = Html.map Followed (richText links response)
        }


{-| A message under its label, if it has one; an empty node for an empty doc.
One line of at most 200 characters is shown whole. Any other message is folded
to its first line, cut at that length, or away entirely when it has none. An
open one with an `openSummary` reads that where the label and first line stood.
-}
messageEvents :
    { part : String
    , label : Maybe String
    , openSummary : Maybe String
    , open : Bool
    , doc : RichText.Doc
    , viewLine : List Inline -> List (Html FoldEvent)
    , whole : Html FoldEvent
    }
    -> Html FoldEvent
messageEvents message =
    let
        said : List (Html FoldEvent)
        said =
            message.label
                |> Maybe.map (\label -> [ span [ class "said-by" ] [ text label ], text " " ])
                |> Maybe.withDefault []

        summaryOf : List (Html FoldEvent) -> List (Html FoldEvent)
        summaryOf line =
            case ( message.open, message.openSummary ) of
                ( True, Just words ) ->
                    [ text words ]

                _ ->
                    said ++ line

        folded : List (Html FoldEvent) -> Html FoldEvent
        folded line =
            div [ attribute "data-part" message.part ]
                [ details
                    (on "toggle" (Decode.map Toggled toggledOpen) :: openAttributes message.open)
                    [ summary [] (summaryOf line)
                    , div [ attribute "data-part" "rest" ] [ message.whole ]
                    ]
                ]

        firstLineOf : List Inline -> Html FoldEvent
        firstLineOf line =
            span [ attribute "data-part" "first-line" ] (message.viewLine line)
    in
    case RichText.firstLine message.doc of
        Just ( line, rest ) ->
            case ( RichText.shorten 200 line, rest ) of
                ( Nothing, [] ) ->
                    div [ attribute "data-part" message.part ] (said ++ [ message.whole ])

                ( shortened, _ ) ->
                    folded [ firstLineOf (Maybe.withDefault line shortened) ]

        Nothing ->
            if List.isEmpty message.doc then
                text ""

            else
                folded []


{-| The flag, drawn lazily like `lazyRichText`.
-}
lazyWaiting : Links msg -> (Bool -> msg) -> Bool -> Board.Waiting -> Html msg
lazyWaiting links onToggle open waiting =
    Html.map (fromFoldEvent links onToggle)
        (lazyWaitingEvents waiting.waitingFor open waiting.messageDoc links.prefixes links.project)


lazyWaitingEvents : String -> Bool -> RichText.Doc -> List String -> String -> Html FoldEvent
lazyWaitingEvents =
    Html.Lazy.lazy5 (\waitingFor open message prefixes project -> waitingEvents waitingFor open message prefixes project)


{-| A message of one line is shown whole. A longer one is folded to its first
line, or away entirely when it has none.
-}
waitingEvents : String -> Bool -> RichText.Doc -> List String -> String -> Html FoldEvent
waitingEvents waitingFor open message prefixes project =
    let
        links : Links LinkEvent
        links =
            eventLinks prefixes project

        flagAttribute : Attribute FoldEvent
        flagAttribute =
            attribute "data-part" "waiting"

        reason : List (Html FoldEvent)
        reason =
            [ text ("waiting: " ++ waitingFor) ]

        unfolded : List (Html FoldEvent) -> Html FoldEvent
        unfolded below =
            div [ flagAttribute ] (div [ attribute "data-part" "waiting-for" ] reason :: below)

        folded : List (Html FoldEvent) -> RichText.Doc -> Html FoldEvent
        folded line rest =
            div [ flagAttribute ]
                [ details
                    (on "toggle" (Decode.map Toggled toggledOpen) :: openAttributes open)
                    [ summary [] (span [ attribute "data-part" "waiting-for" ] reason :: line)
                    , Html.map Followed (div [ attribute "data-part" "rest" ] [ richText links rest ])
                    ]
                ]
    in
    case RichText.firstLine message of
        Just ( _, [] ) ->
            unfolded [ Html.map Followed (richText links message) ]

        Just ( line, rest ) ->
            folded [ Html.map Followed (span [ attribute "data-part" "first-line" ] (viewInlines links line)) ] rest

        Nothing ->
            if List.isEmpty message then
                unfolded []

            else
                folded [] message


viewCount : { answered : Int, total : Int } -> Html msg
viewCount count =
    span [ attribute "data-part" "count", class "count" ]
        [ span [ attribute "data-part" "figure" ]
            [ text (String.fromInt count.answered ++ "/" ++ String.fromInt count.total) ]
        , span [ attribute "data-part" "label" ] [ text "answered" ]
        ]


activityName : Activity -> String
activityName activity =
    case activity of
        Inactive ->
            "inactive"

        Active ->
            "active"

        ActiveTyping ->
            "active"

        StartingHere ->
            "inactive"


viewActiveLabel : Activity -> List (Html msg)
viewActiveLabel activity =
    case activity of
        Active ->
            [ activeLabel ]

        ActiveTyping ->
            [ activeLabel ]

        StartingHere ->
            []

        Inactive ->
            []


activeLabel : Html msg
activeLabel =
    span [ attribute "data-part" "active-label", class "on" ] [ text "active" ]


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


linksOf :
    { a
        | prefixes : List String
        , onBead : String -> msg
        , onBeadHover : String -> Anchor -> msg
        , onBeadLeave : msg
        , project : String
        , onFile : String -> Maybe Int -> msg
    }
    -> Links msg
linksOf config =
    { prefixes = config.prefixes
    , onBead = config.onBead
    , onBeadHover = config.onBeadHover
    , onBeadLeave = config.onBeadLeave
    , project = config.project
    , onFile = config.onFile
    , linkFiles = True
    }


{-| A source under its key in the stack; an empty node for Nothing.
-}
viewSourceSlot : Links msg -> (String -> Bool -> msg) -> ( String, Maybe (Source msg) ) -> ( String, Html msg )
viewSourceSlot links onToggle ( key, held ) =
    ( "source-" ++ key, Maybe.withDefault (text "") (Maybe.map (viewSource links onToggle) held) )


{-| A source of a stack: its name, its
title when it is a bead that has one, its briefing, whether the rest of the
briefing is open, and its cards.
-}
type alias Source msg =
    { name : String
    , title : Maybe String
    , briefing : RichText.Doc
    , open : Bool
    , cards : List ( String, Html msg )
    }


viewSource : Links msg -> (String -> Bool -> msg) -> Source msg -> Html msg
viewSource links onToggle source =
    -- Keyed so a card keeps its DOM nodes when another is inserted before it
    -- within the source.
    Keyed.node "div"
        [ attribute "data-part" "source", class "src" ]
        (( "briefing", lazyBriefing links onToggle source ) :: source.cards)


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


{-| A source's line and briefing, drawn lazily like `lazyRichText`. The title
goes in as a string, empty for none, as a new `Just` would defeat the laziness.
-}
lazyBriefing : Links msg -> (String -> Bool -> msg) -> Source msg -> Html msg
lazyBriefing links onToggle source =
    Html.map (fromFoldEvent links (onToggle source.name))
        (lazyBriefingEvents source.name (Maybe.withDefault "" source.title) source.open source.briefing links.prefixes links.project)


lazyBriefingEvents : String -> String -> Bool -> RichText.Doc -> List String -> String -> Html FoldEvent
lazyBriefingEvents =
    Html.Lazy.lazy6 (\name title open briefing prefixes project -> briefingEvents name title open briefing prefixes project)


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
parts, because the page's message functions are new each draw and would defeat them.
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


richTextEvents : RichText.Doc -> List String -> String -> Html LinkEvent
richTextEvents doc prefixes project =
    richText (eventLinks prefixes project) doc


briefingEvents : String -> String -> Bool -> RichText.Doc -> List String -> String -> Html FoldEvent
briefingEvents name title open briefing prefixes project =
    let
        links : Links LinkEvent
        links =
            eventLinks prefixes project

        { line, rest } =
            Repeats.briefing { project = project, prefixes = prefixes } name title briefing

        parts : List (Html FoldEvent)
        parts =
            List.map (Html.map Followed) (sourceLineParts links (sourceName name title) line)

        lineAttribute : Attribute FoldEvent
        lineAttribute =
            attribute "data-part" "source-line"

        briefingAttribute : Attribute FoldEvent
        briefingAttribute =
            attribute "data-part" "briefing"
    in
    if List.isEmpty rest then
        div [ briefingAttribute ] [ div [ lineAttribute ] parts ]

    else
        details
            (briefingAttribute
                :: on "toggle" (Decode.map Toggled toggledOpen)
                :: openAttributes open
            )
            [ summary [ lineAttribute ] parts
            , Html.map Followed (div [ attribute "data-part" "rest" ] (viewBlocks links rest))
            ]


sourceName : String -> String -> String
sourceName name title =
    if title == "" then
        name

    else
        name ++ ": " ++ title


sourceLineParts : Links msg -> String -> Maybe (List Inline) -> List (Html msg)
sourceLineParts links name line =
    span [ attribute "data-part" "source-name" ] [ text name ]
        :: (case line of
                Just inlines ->
                    [ text " · ", span [ attribute "data-part" "first-line" ] (viewInlines links inlines) ]

                Nothing ->
                    []
           )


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


{-| What the title box holds: the title read, or why there is none.
-}
type BeadTitle
    = TitleShown String
    | TitleFailed String


{-| The box that shows a bead's title while the pointer is on its link. With an
anchor it is placed under the link; with none it is drawn where it is put.
-}
beadTitle : { anchor : Maybe Anchor, content : BeadTitle } -> Html msg
beadTitle config =
    let
        ( state, words ) =
            case config.content of
                TitleShown title ->
                    ( "title", title )

                TitleFailed error ->
                    ( "error", error )

        box : List (Attribute a) -> Html a
        box extra =
            div
                ([ class "bead-title-box"
                 , attribute "data-piece" "bead-title"
                 , attribute "data-state" state
                 ]
                    ++ extra
                )
                [ text words ]
    in
    case config.anchor of
        Nothing ->
            box []

        Just anchor ->
            div
                [ class "bead-title-place"
                , style "position" "absolute"
                , style "top" (String.fromFloat anchor.bottom ++ "px")
                , style "left" "0"
                , style "right" "0"
                , style "display" "flex"
                , style "pointer-events" "none"
                ]
                [ div
                    [ style "flex-basis" (String.fromFloat anchor.left ++ "px")
                    , style "flex-shrink" "1"
                    , style "flex-grow" "0"
                    ]
                    []
                , box [ style "flex-shrink" "0" ]
                ]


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


{-| What an inline draws.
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
link cannot hold a link.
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


{-| What the bead panel holds: nothing yet, the bead, or why there is none.
-}
type BeadContent
    = BeadLoading
    | BeadShown Bead
    | BeadFailed String


{-| The panel over the board that shows a bead, its id first, a close button
always, and the bead's parts when it has them.
-}
beadPanel : { id : String, content : BeadContent, onClose : msg } -> Html msg
beadPanel config =
    div
        [ class "bead-panel"
        , attribute "data-piece" "bead-panel"
        , attribute "data-state" (beadState config.content)
        ]
        (div [ class "bead-head" ]
            [ span [ attribute "data-part" "id", class "bead-id" ] [ text config.id ]
            , button [ attribute "data-part" "close", onClick config.onClose ] [ text "Close" ]
            ]
            :: viewBeadContent config.content
        )


beadState : BeadContent -> String
beadState content =
    case content of
        BeadLoading ->
            "loading"

        BeadShown _ ->
            "shown"

        BeadFailed _ ->
            "error"


viewBeadContent : BeadContent -> List (Html msg)
viewBeadContent content =
    case content of
        BeadLoading ->
            []

        BeadShown bead ->
            div [ attribute "data-part" "title", class "bead-title" ] [ text bead.title ]
                :: viewBeadLabels bead.labels
                ++ div [ attribute "data-part" "status", class "bead-status" ] [ text bead.status ]
                :: List.filterMap identity
                    [ viewBeadField "description" "Description" bead.description
                    , viewBeadField "design" "Design" bead.design
                    , viewBeadField "acceptance-criteria" "Acceptance criteria" bead.acceptanceCriteria
                    , viewBeadField "notes" "Notes" bead.notes
                    ]

        BeadFailed error ->
            [ div [ attribute "data-part" "error", class "bead-error" ] [ text error ] ]


{-| The line of a bead's labels, a tag each; nothing when there are none.
-}
viewBeadLabels : List String -> List (Html msg)
viewBeadLabels labels =
    if List.isEmpty labels then
        []

    else
        [ div [ attribute "data-part" "labels", class "bead-tags" ]
            (List.map beadTag labels)
        ]


beadTag : String -> Html msg
beadTag label =
    span [ attribute "data-part" "label", class "bead-tag" ] [ text label ]


viewBeadField : String -> String -> Maybe String -> Maybe (Html msg)
viewBeadField part label value_ =
    Maybe.map
        (\body ->
            div [ class "bead-field" ]
                [ div [ class "bead-label" ] [ text label ]
                , div [ attribute "data-part" part, style "white-space" "pre-wrap" ] [ text body ]
                ]
        )
        value_


{-| One project's board: its name over the stacks it is given, one under another,
each keyed by its session so a stack keeps its place in the page as others come and go.
-}
board : { project : String, stacks : List ( String, Html msg ) } -> Html msg
board config =
    div [ attribute "data-piece" "board", attribute "data-state" "default" ]
        [ h2 [ attribute "data-part" "project" ] [ text config.project ]
        , Keyed.node "div" [ class "board-stacks" ] config.stacks
        ]


{-| The projects' boards in a row that wraps: each board is one lane, keyed by its project.
-}
lanes : List ( String, Html msg ) -> Html msg
lanes boards =
    Keyed.node "div" [ attribute "data-piece" "lanes", attribute "data-state" "default" ] boards


{-| The page's heading, over a line that counts the stacks and their open,
answered and parked cards. With no counts it is the heading alone.
-}
masthead : Maybe { stacks : Int, open : Int, answered : Int, parked : Int } -> Html msg
masthead counts =
    headed counts []


{-| What the masthead says of notifications: a button that shows whether they are
on for this device, over why the last press was not applied, or that the browser
refuses them.
-}
type Notifying msg
    = Offered { on : Bool, refused : Maybe String, onPress : msg }
    | Blocked


{-| The masthead with its word on notifications under the count.
-}
notifyingMasthead : Maybe { stacks : Int, open : Int, answered : Int, parked : Int } -> Notifying msg -> Html msg
notifyingMasthead counts notifying =
    headed counts
        (case notifying of
            Offered offer ->
                button [ attribute "data-part" "notify", onClick offer.onPress ]
                    [ text
                        (if offer.on then
                            "Notifying this device"

                         else
                            "Notify me"
                        )
                    ]
                    :: (offer.refused
                            |> Maybe.map (\why -> [ div [ attribute "data-part" "refused", class "refused" ] [ text ("Not applied: " ++ why) ] ])
                            |> Maybe.withDefault []
                       )

            Blocked ->
                [ p [ attribute "data-part" "blocked" ] [ text "Notifications are blocked for docket in this browser" ] ]
        )


headed : Maybe { stacks : Int, open : Int, answered : Int, parked : Int } -> List (Html msg) -> Html msg
headed counts below =
    div [ attribute "data-piece" "masthead", attribute "data-state" "default" ]
        ((case counts of
            Just shown ->
                [ p [ attribute "data-part" "summary" ] [ text (summaryLine shown) ] ]

            Nothing ->
                []
         )
            ++ below
        )


summaryLine : { stacks : Int, open : Int, answered : Int, parked : Int } -> String
summaryLine counts =
    String.fromInt counts.stacks
        ++ (if counts.stacks == 1 then
                " stack: "

            else
                " stacks: "
           )
        ++ String.fromInt counts.open
        ++ " open, "
        ++ String.fromInt counts.answered
        ++ " answered, "
        ++ String.fromInt counts.parked
        ++ " parked"


{-| The links to the Threads, Work, Backlog and Feed tabs, the current screen's marked;
Threads counts the threads waiting and Work the units and sessions that wait on
the owner in their terminal, then the idle sessions, when there are any. Backlog counts the ready beads, none
included, unless there is no count yet. Feed counts the unread entries, when
there are any. A plain click sends
`onOpen` with the tab's screen; any other click is the browser's.
-}
tabs : { current : String, waiting : Maybe Int, blocked : Int, idle : Int, ready : Maybe Int, unread : Int, onOpen : String -> msg } -> Html msg
tabs config =
    let
        tab : { screen : String, address : String, name : String } -> Html msg
        tab shown =
            a
                (href shown.address
                    :: preventDefaultOn "click" (plainClick (config.onOpen shown.screen))
                    :: (if shown.screen == config.current then
                            [ attribute "aria-current" "page" ]

                        else
                            []
                       )
                )
                [ text shown.name ]

        threads : String
        threads =
            case config.waiting of
                Just 0 ->
                    "Threads"

                Just waiting ->
                    "Threads (" ++ String.fromInt waiting ++ ")"

                Nothing ->
                    "Threads"

        workCounts : String
        workCounts =
            [ ( config.blocked, "blocked" ), ( config.idle, "idle" ) ]
                |> List.filter (\( count, _ ) -> count > 0)
                |> List.map (\( count, word ) -> String.fromInt count ++ " " ++ word)
                |> String.join ", "

        workName : String
        workName =
            if workCounts == "" then
                "Work"

            else
                "Work (" ++ workCounts ++ ")"

        backlogName : String
        backlogName =
            case config.ready of
                Just ready ->
                    "Backlog (" ++ String.fromInt ready ++ " ready)"

                Nothing ->
                    "Backlog"

        feedName : String
        feedName =
            if config.unread == 0 then
                "Feed"

            else
                "Feed (" ++ String.fromInt config.unread ++ ")"

        -- How much room the names take, which the style cannot measure.
        length : String
        length =
            namesLength (String.length (threads ++ workName ++ backlogName ++ feedName))
    in
    nav [ attribute "data-piece" "tabs", attribute "data-state" "default", attribute "data-names" length ]
        [ tab { screen = "board", address = "/", name = threads }
        , tab { screen = "work", address = "/work", name = workName }
        , tab { screen = "backlog", address = "/backlog", name = backlogName }
        , tab { screen = "feed", address = "/feed", name = feedName }
        ]


{-| Which widths the tabs' names, of this many characters together, need a
second line at: "long" ones on any phone, "full" ones on a narrow phone only.
-}
namesLength : Int -> String
namesLength characters =
    if characters > 52 then
        "long"

    else if characters > 48 then
        "full"

    else
        "short"


{-| The Feed tab: the given entries under their ids, or that there is nothing to
read.
-}
feed : List ( String, Html msg ) -> Html msg
feed entries =
    let
        ( state, shown ) =
            if List.isEmpty entries then
                ( "empty", [ ( "nothing", p [] [ text "Nothing to read" ] ) ] )

            else
                ( "default", entries )
    in
    Keyed.node "section" [ attribute "data-piece" "feed", attribute "data-state" state ] shown


{-| An unread entry of the feed: its title, who posted it and when, its text, why
docket refused to mark it read, and "Mark read".
-}
feedEntry :
    { links : Links msg
    , title : String
    , titleDoc : RichText.Doc
    , session : String
    , project : String
    , time : String
    , doc : RichText.Doc
    , refused : Maybe String
    , onRead : msg
    }
    -> Html msg
feedEntry config =
    article [ attribute "data-piece" "feed-entry", attribute "data-state" "default" ]
        [ div [ attribute "data-part" "title" ] [ richText config.links config.titleDoc ]
        , div [ attribute "data-part" "about" ]
            [ span [] [ text config.session ]
            , span [] [ text config.project ]
            , span [] [ text config.time ]
            ]
        , richText config.links config.doc
        , case config.refused of
            Just why ->
                div [ attribute "data-part" "refused" ] [ text ("Not sent: " ++ why) ]

            Nothing ->
                text ""
        , button
            [ attribute "data-part" "mark-read"
            , type_ "button"
            , attribute "aria-label" ("Mark read " ++ config.title)
            , onClick config.onRead
            ]
            [ text "Mark read" ]
        ]


{-| The message of a click with the main button and no modifier held, which
keeps the browser from following the link; fails for any other click.
-}
plainClick : msg -> Decode.Decoder ( msg, Bool )
plainClick msg =
    Decode.map5 (\button ctrl meta shift alt -> button == 0 && not (ctrl || meta || shift || alt))
        (Decode.field "button" Decode.int)
        (Decode.field "ctrlKey" Decode.bool)
        (Decode.field "metaKey" Decode.bool)
        (Decode.field "shiftKey" Decode.bool)
        (Decode.field "altKey" Decode.bool)
        |> Decode.andThen
            (\plain ->
                if plain then
                    Decode.succeed ( msg, True )

                else
                    Decode.fail "the browser takes this click"
            )


{-| The hint beside the Report button that names the key which shows the key list.
-}
keysHint : Html msg
keysHint =
    span [ attribute "data-part" "keys-hint", class "hint" ]
        (keycapOf Keys.ToggleKeyList ++ [ text (meaningOf Keys.ToggleKeyList) ])


meaningOf : Keys.Action -> String
meaningOf action =
    Keys.table
        |> List.filter (\row -> Keys.keyOf action == List.head row.keys)
        |> List.head
        |> Maybe.map .meaning
        |> Maybe.withDefault ""


{-| The panel that lists every key the page takes, the page's keys then a card's,
with a Close button.
-}
keyList : { onClose : msg } -> Html msg
keyList config =
    keyPanel config.onClose
        [ keyGroup "On the page" (rowsIn Keys.Page)
        , keyGroup "On a thread" (rowsIn Keys.Card)
        ]


{-| The key list of a tab that shows no thread: only the report, key
list and close keys work there, and a bead's keys where beads are listed.
-}
threadlessKeyList : { onClose : msg, beads : Bool } -> Html msg
threadlessKeyList config =
    let
        works : Keys.Row -> Bool
        works row =
            List.member (row.action 0) [ Keys.OpenReport, Keys.ToggleKeyList, Keys.Close ]
    in
    keyPanel config.onClose
        (keyGroup "On the page" (List.filter works (rowsIn Keys.Page))
            :: (if config.beads then
                    [ keyGroup "On a bead" (rowsIn Keys.Bead) ]

                else
                    []
               )
        )


{-| The dialog that says the thread being typed in went, over the whole page, with
its question, what was typed, if anything, and an OK button. The button is left
out of the Tab order, so that Enter and Space never press it.
-}
lostThread : { question : String, typed : String, sent : Bool, onClose : msg } -> Html msg
lostThread config =
    let
        words : String
        words =
            if config.sent then
                "This thread was sent from another page while you were typing"

            else
                "This thread was withdrawn while you were typing"
    in
    div [ class "lost-thread-cover" ]
        [ div
            [ class "lost-thread"
            , attribute "data-piece" "lost-thread"
            , attribute "data-state" "default"
            , attribute "role" "alertdialog"
            , attribute "aria-modal" "true"
            , attribute "aria-label" words
            ]
            [ p [ attribute "data-part" "notice" ] [ text words ]
            , p [ attribute "data-part" "question", class "question" ] [ text config.question ]
            , if String.trim config.typed == "" then
                text ""

              else
                p [ attribute "data-part" "typed" ] [ text config.typed ]
            , button [ attribute "data-part" "close", tabindex -1, onClick config.onClose ] [ text "OK" ]
            ]
        ]


keyPanel : msg -> List (Html msg) -> Html msg
keyPanel onClose groups =
    div
        [ class "key-list"
        , attribute "data-piece" "key-list"
        , attribute "data-state" "default"
        ]
        (div [ class "key-list-head" ] [ button [ attribute "data-part" "close", onClick onClose ] [ text "Close" ] ]
            :: groups
        )


rowsIn : Keys.Scope -> List Keys.Row
rowsIn scope =
    List.filter (\row -> row.scope == scope) Keys.table


keyGroup : String -> List Keys.Row -> Html msg
keyGroup heading rows =
    div [ attribute "data-part" "group" ]
        (h3 [] [ text heading ] :: List.map keyRow rows)


keyRow : Keys.Row -> Html msg
keyRow row =
    div [ attribute "data-part" "row" ]
        (keyRowCaps row ++ [ text (" " ++ row.meaning) ])


keyRowCaps : Keys.Row -> List (Html msg)
keyRowCaps row =
    case ( row.shown, row.keys ) of
        ( Keys.Range, first :: rest ) ->
            [ keycap first
            , text "to"
            , keycap (List.foldl (\key _ -> key) first rest)
            ]

        _ ->
            row.keys
                |> List.map keycap
                |> List.intersperse (text ", ")


{-| The bar fixed at the top of the window: the page's heading, the tabs, the
keys hint when asked for, the start button, the Report button and the Reports
button.
-}
bar : { tabs : Html msg, hint : Bool, start : Html msg, onReport : msg, reports : Html msg } -> Html msg
bar config =
    div [ id "bar", attribute "data-piece" "bar", attribute "data-state" "default" ]
        [ h1 [] [ text "Docket" ]
        , config.tabs
        , if config.hint then
            keysHint

          else
            text ""
        , config.start
        , reportButton { onOpen = config.onReport }
        , config.reports
        ]


{-| The button that opens the start form, marked while a start waits out of
sight.
-}
startButton : { unsent : Bool, onOpen : msg } -> Html msg
startButton config =
    button
        [ id "start-button"
        , class "start-button"
        , attribute "data-piece" "start-button"
        , attribute "data-state" "default"
        , onClick config.onOpen
        ]
        (text "Start a session"
            :: (if config.unsent then
                    [ span [ attribute "data-part" "unsent", class "unsent" ] [ text (unsentLabel False) ] ]

                else
                    []
               )
        )


{-| The form that starts a session: a project, a mode and a first prompt. While
its start waits for docket nothing on it can be changed or sent.

A form on beads names their project instead of offering a choice, and with no
bead left cannot be sent. Each held refused start has a line.

-}
startBox :
    { projects : Result String (List String)
    , project : String
    , mode : String
    , prompt : String
    , beads : Maybe (List String)
    , waiting : Bool
    , refused : Maybe String
    , held : List { project : String, why : String }
    , onProject : String -> msg
    , onMode : String -> msg
    , onPrompt : String -> msg
    , onSubmit : msg
    , onClose : msg
    }
    -> Html msg
startBox config =
    let
        choice : List (Html.Attribute msg) -> String -> String -> (String -> msg) -> String -> Html msg
        choice extra group chosen onPick option =
            label []
                [ input
                    ([ type_ "radio"
                     , name group
                     , value option
                     , checked (option == chosen)
                     , disabled config.waiting
                     , onClick (onPick option)
                     ]
                        ++ extra
                    )
                    []
                , text option
                ]

        firstField : Bool -> List (Html.Attribute msg)
        firstField isFirst =
            if isFirst then
                [ id "start-first-field" ]

            else
                []
    in
    div
        [ id "start-box"
        , class "start-box"
        , attribute "data-piece" "start-box"
        , attribute "data-state" "default"

        -- A waiting form has no field to focus and takes the focus itself.
        , tabindex -1
        ]
        ([ fieldset []
            (legend [] [ text "Project" ]
                :: (if config.beads == Nothing then
                        projectChoices (choice (firstField True)) (choice []) config

                    else
                        [ div [ attribute "data-part" "project" ] [ text config.project ] ]
                   )
            )
         , fieldset []
            (legend [] [ text "Mode" ]
                :: List.indexedMap
                    (\index -> choice (firstField (index == 0 && config.beads /= Nothing)) "start-mode" config.mode config.onMode)
                    [ "auto", "bypassPermissions" ]
            )
         , textarea
            [ id "start-prompt"
            , attribute "aria-label" "First prompt"
            , placeholder "First prompt"
            , value config.prompt
            , disabled config.waiting
            , onInput config.onPrompt
            ]
            []
         , button [ id "start-submit", attribute "data-part" "submit", disabled (config.waiting || config.beads == Just []), onClick config.onSubmit ] [ text "Start" ]
         , button [ id "start-close", attribute "data-part" "close", onClick config.onClose ] [ text "Close" ]
         , if config.waiting then
            div [ attribute "data-part" "unsent", class "unsent" ] [ text (unsentLabel False) ]

           else
            text ""
         , case config.refused of
            Just why ->
                div [ attribute "data-part" "refused", class "refused" ] [ text why ]

            Nothing ->
                text ""
         ]
            ++ List.map
                (\held -> div [ attribute "data-part" "held", class "refused" ] [ text ("A start in " ++ held.project ++ " was refused: " ++ held.why) ])
                config.held
        )


{-| The start form's project choices, the first drawn by first, and why there are
none to choose from.
-}
projectChoices :
    (String -> String -> (String -> msg) -> String -> Html msg)
    -> (String -> String -> (String -> msg) -> String -> Html msg)
    ->
        { a
            | projects : Result String (List String)
            , project : String
            , waiting : Bool
            , onProject : String -> msg
        }
    -> List (Html msg)
projectChoices first rest config =
    let
        listed : List String
        listed =
            Result.withDefault [] config.projects

        -- A waiting start shows its project even when the list does not.
        offered : List String
        offered =
            if config.waiting && not (List.member config.project listed) then
                listed ++ [ config.project ]

            else
                listed
    in
    List.indexedMap
        (\index ->
            (if index == 0 then
                first

             else
                rest
            )
                "start-project"
                config.project
                config.onProject
        )
        offered
        ++ (case config.projects of
                Ok _ ->
                    []

                Err why ->
                    [ div [ class "refused" ] [ text why ] ]
           )


{-| The button that starts a session on the ticked beads, counting them. While
any is ticked its line stays in view under the bar.
-}
selectionButton : { count : Int, onStart : msg } -> Html msg
selectionButton config =
    let
        ( label, kept ) =
            if config.count == 0 then
                ( "Start work on selected", [] )

            else
                -- Main scrolls beads clear of the line by this id.
                ( "Start work on selected (" ++ String.fromInt config.count ++ ")", [ id "selection-bar" ] )
    in
    div (class "selection-bar" :: kept)
        [ button [ id "start-selected", disabled (config.count == 0), onClick config.onStart ] [ text label ] ]


{-| Whether the scheduler is on, over one button for the other state, with the
mark of a press not yet sent and why the last press was not applied.
-}
schedulerSwitch : { on : Bool, unsent : Bool, refused : Maybe String, onPress : Bool -> msg } -> Html msg
schedulerSwitch config =
    let
        ( state, press ) =
            if config.on then
                ( "Scheduler on", "Stop the scheduler" )

            else
                ( "Scheduler off", "Start the scheduler" )
    in
    div [ class "scheduler", attribute "data-piece" "scheduler", attribute "data-state" "default" ]
        (List.filterMap identity
            [ Just (button [ onClick (config.onPress (not config.on)) ] [ text press ])
            , Just (span [ attribute "data-part" "state" ] [ text state ])
            , if config.unsent then
                Just (div [ attribute "data-part" "unsent", class "unsent" ] [ text (unsentLabel False) ])

              else
                Nothing
            , Maybe.map (\why -> div [ attribute "data-part" "refused", class "refused" ] [ text ("Not applied: " ++ why) ]) config.refused
            ]
        )


{-| The button that opens the report box.
-}
reportButton : { onOpen : msg } -> Html msg
reportButton config =
    button
        [ id "report-button"
        , class "report-button"
        , attribute "data-piece" "report-button"
        , attribute "data-state" "default"
        , onClick config.onOpen
        ]
        (text "Report" :: keycapOf Keys.OpenReport)


{-| The button that opens and closes the list of reports, counting those not
handled yet.
-}
reportsButton : { unhandled : Int, onPress : msg } -> Html msg
reportsButton config =
    button
        [ class "reports-button"
        , attribute "data-piece" "reports-button"
        , attribute "data-state" "default"
        , onClick config.onPress
        ]
        [ text
            (if config.unhandled == 0 then
                "Reports"

             else
                "Reports (" ++ String.fromInt config.unhandled ++ ")"
            )
        ]


{-| A report as its line in the list shows it. at is the time as shown, and
status is the bead's state or why there is none; "" is a part not known.
-}
type alias ReportLine =
    { id : String
    , at : Maybe String
    , text : String
    , files : List String
    , bead : Maybe { id : String, title : String, status : String }
    }


{-| The list of the reports not closed: those not handled yet above those in a
bead.
-}
reportList : { unhandled : List ReportLine, inBead : List ReportLine, links : Links msg, onClose : msg } -> Html msg
reportList config =
    let
        group : String -> String -> List ReportLine -> List (Html msg)
        group state heading lines =
            if List.isEmpty lines then
                []

            else
                [ div [ attribute "data-part" "group", attribute "data-state" state ]
                    (h2 [ attribute "data-part" "heading" ] [ text (heading ++ " (" ++ String.fromInt (List.length lines) ++ ")") ]
                        :: List.map (reportLine config.links) lines
                    )
                ]

        groups : List (Html msg)
        groups =
            group "unhandled" "Not handled yet" config.unhandled
                ++ group "in-bead" "In a bead" config.inBead
    in
    div
        [ class "report-list"
        , attribute "data-piece" "reports-list"
        , attribute "data-state" "default"
        ]
        (button [ attribute "data-part" "close", onClick config.onClose ] [ text "Close" ]
            :: (if List.isEmpty groups then
                    [ p [] [ text "No open reports" ] ]

                else
                    groups
               )
        )


reportLine : Links msg -> ReportLine -> Html msg
reportLine links line =
    let
        part : String -> List (Html msg) -> Html msg
        part name =
            span [ attribute "data-part" name ]

        known : String -> String -> Maybe (Html msg)
        known name words =
            if words == "" then
                Nothing

            else
                Just (part name [ text words ])

        said : Html msg
        said =
            if line.text /= "" then
                div [ attribute "data-part" "text" ] [ text line.text ]

            else if not (List.isEmpty line.files) then
                div [ attribute "data-part" "files" ] [ text (String.join ", " line.files) ]

            else
                div [ attribute "data-part" "lost" ] [ text "its text is no longer in docket's log files" ]

        beadParts : List (Html msg)
        beadParts =
            case line.bead of
                Just bead ->
                    [ div []
                        (List.filterMap identity
                            [ Just (part "bead" (textLinks links bead.id))
                            , known "title" bead.title
                            , known "status" bead.status
                            ]
                        )
                    ]

                Nothing ->
                    []
    in
    div [ attribute "data-part" "report" ]
        (div []
            (List.filterMap identity
                [ Just (part "id" [ text line.id ])
                , Maybe.map (\at -> part "at" [ text at ]) line.at
                ]
            )
            :: said
            :: beadParts
        )


{-| The report box: a text area, a drop area over a file input with the chosen
file names, File, Cancel and what is unsent. Enter submits, as onPlainEnter has it.
-}
reportBox :
    { text : String
    , files : List String
    , unsent : Html msg
    , onType : String -> msg
    , onFiles : List Outbox.Attachment -> msg
    , onDragOver : msg
    , onSubmit : msg
    , onCancel : msg
    , shift : Maybe (ShiftKey msg)
    }
    -> Html msg
reportBox config =
    div
        [ id "report-box"
        , class "report-box"
        , attribute "data-piece" "report-box"
        , attribute "data-state" (reportBoxState config.text)
        ]
        [ textarea
            ([ id "report-text"
             , attribute "data-part" "text"
             , value config.text
             , onInput config.onType
             ]
                ++ onPlainEnter config.shift config.onSubmit
            )
            []
        , label
            [ attribute "data-part" "dropzone"
            , preventDefaultOn "dragover" (Decode.succeed ( config.onDragOver, True ))
            , preventDefaultOn "drop" (Decode.map (\files -> ( config.onFiles files, True )) (Decode.at [ "dataTransfer", "files" ] (Decode.list attachmentDecoder)))
            ]
            [ input
                ([ id "report-files"
                 , attribute "data-part" "files"
                 , type_ "file"
                 , multiple True
                 , on "change" (Decode.map config.onFiles (Decode.at [ "target", "files" ] (Decode.list attachmentDecoder)))
                 ]
                    -- Emptying the input lets the same file be chosen again.
                    ++ (if List.isEmpty config.files then
                            [ value "" ]

                        else
                            []
                       )
                )
                []
            , text "Drop files here, or click to choose"
            ]
        , div [] (List.map (\name -> div [] [ text name ]) config.files)
        , button [ id "report-send", attribute "data-part" "file", onClick config.onSubmit ] [ text "File" ]
        , button [ id "report-cancel", attribute "data-part" "cancel", onClick config.onCancel ] [ text "Cancel" ]
        , config.unsent
        ]


attachmentDecoder : Decode.Decoder Outbox.Attachment
attachmentDecoder =
    Decode.map2 Outbox.Attachment (Decode.field "name" Decode.string) Decode.value


{-| The list of reports filed and not yet confirmed, oldest first; one with
actions was refused and can be put back, unless the box holds something, or
discarded.
-}
unsentReports : List { name : String, state : String, actions : Maybe { boxHolds : Bool, onPutBack : msg, onDiscard : msg } } -> Html msg
unsentReports reports =
    div
        [ class "unsent-reports"
        , attribute "data-piece" "unsent-reports"
        , attribute "data-state" "default"
        ]
        (div [ attribute "data-part" "title" ] [ text "Not sent yet" ]
            :: List.map unsentReport reports
        )


unsentReport : { name : String, state : String, actions : Maybe { boxHolds : Bool, onPutBack : msg, onDiscard : msg } } -> Html msg
unsentReport report =
    div
        (attribute "data-part" "report"
            :: (case report.actions of
                    Just _ ->
                        [ class "refused" ]

                    Nothing ->
                        []
               )
        )
        ([ div [ attribute "data-part" "text" ] [ text report.name ]
         , div [ attribute "data-part" "state" ] [ text report.state ]
         ]
            ++ (case report.actions of
                    Just actions ->
                        [ button [ attribute "data-part" "put-back", disabled actions.boxHolds, onClick actions.onPutBack ] [ text "Put back" ]
                        , button [ attribute "data-part" "discard", onClick actions.onDiscard ] [ text "Discard" ]
                        ]

                    Nothing ->
                        []
               )
        )


reportBoxState : String -> String
reportBoxState text_ =
    if text_ /= "" then
        "with text"

    else
        "empty"


{-| Saves with Enter in a text box, leaving any other Enter to the browser, which
makes a new line. On a computer the event's Shift says which. A phone's keyboard
turns Shift on by itself, so there the event's Shift says nothing: Enter saves
unless Shift is held down or was pressed since the text last changed.
-}
onPlainEnter : Maybe (ShiftKey msg) -> msg -> List (Attribute msg)
onPlainEnter shift save =
    custom "keydown" (Keys.event |> Decode.andThen (textKeydown shift save))
        :: (Maybe.map onShiftLetGo shift |> Maybe.withDefault [])


{-| onPlainEnter, with Esc cancelling and going no further.
-}
onEnterOrEsc : Maybe (ShiftKey msg) -> msg -> msg -> List (Attribute msg)
onEnterOrEsc shift save cancel =
    let
        keydown : Maybe String -> Decode.Decoder { message : msg, stopPropagation : Bool, preventDefault : Bool }
        keydown named =
            if named == Keys.keyOf Keys.Close then
                Decode.succeed { message = cancel, stopPropagation = True, preventDefault = True }

            else
                textKeydown shift save named
    in
    custom "keydown" (Keys.event |> Decode.andThen keydown)
        :: (Maybe.map onShiftLetGo shift |> Maybe.withDefault [])


textKeydown : Maybe (ShiftKey msg) -> msg -> Maybe String -> Decode.Decoder { message : msg, stopPropagation : Bool, preventDefault : Bool }
textKeydown shift save named =
    let
        saved : Decode.Decoder { message : msg, stopPropagation : Bool, preventDefault : Bool }
        saved =
            Decode.succeed { message = save, stopPropagation = False, preventDefault = True }
    in
    case shift of
        Just key ->
            if named == Just "Shift" then
                -- Shift stops going down here and coming up in onShiftLetGo: Elm
                -- redraws at once only for an event that stops, so a fast Enter
                -- after either finds the box told of the Shift.
                Decode.succeed { message = key.onPress, stopPropagation = True, preventDefault = False }

            else if savesOnPhone key named then
                saved

            else
                Decode.fail "not an Enter that saves"

        Nothing ->
            if named == Keys.keyOf Keys.Use then
                saved

            else
                Decode.fail "not a plain Enter"


savesOnPhone : ShiftKey msg -> Maybe String -> Bool
savesOnPhone key named =
    not key.held
        && not key.pressed
        && (named == Keys.keyOf Keys.Use || named == Just "S-Enter")


{-| Tells of Shift let go: by its keyup, or by the box losing focus while it is
held, after which no keyup reaches the box.
-}
onShiftLetGo : ShiftKey msg -> List (Attribute msg)
onShiftLetGo key =
    [ stopPropagationOn "keyup"
        (Decode.field "key" Decode.string
            |> Decode.andThen
                (\name ->
                    if name == "Shift" then
                        Decode.succeed ( key.onRelease, True )

                    else
                        Decode.fail "not Shift"
                )
        )
    , on "focusout"
        (if key.held then
            Decode.succeed key.onRelease

         else
            Decode.fail "Shift is not held"
        )
    ]


{-| The line at the bottom of the window about the changes on their way to docket
and whether docket can be reached. With onReload it offers to load the page anew,
on a row under the message.
-}
syncLine : { message : String, onReload : Maybe msg } -> Html msg
syncLine config =
    div
        [ class "sync-line"
        , attribute "data-piece" "sync"
        , attribute "data-state" "default"
        , attribute "role" "status"
        ]
        (case config.onReload of
            Nothing ->
                [ text config.message ]

            Just onReload ->
                text (config.message ++ " ") :: br [] [] :: reloadOffer onReload
        )


{-| The line that says a report was filed.
-}
notice : String -> Html msg
notice message =
    div
        [ id "report-notice"
        , class "report-notice"
        , attribute "data-piece" "notice"
        , attribute "data-state" "default"
        ]
        [ text message ]


{-| The bar offering to load the newer page the server has, of which only
"Reload" can be pressed.
-}
reloadBar : { onReload : msg } -> Html msg
reloadBar config =
    div
        [ id "reload-bar"
        , class "reload-bar"
        , attribute "data-piece" "reload"
        , attribute "data-state" "default"
        ]
        (text "A newer version is ready. "
            :: br [] []
            :: reloadOffer config.onReload
        )


{-| The "Reload" button and what a press of it loses.
-}
reloadOffer : msg -> List (Html msg)
reloadOffer onReload =
    [ button [ onClick onReload, attribute "data-reload" "" ] [ text "Reload" ]
    , text " (text you have typed but not sent is lost)"
    ]


{-| The backlog's field that narrows the listed beads to those with a label.
-}
findField : { words : String, onType : String -> msg } -> Html msg
findField config =
    input
        [ type_ "text"
        , attribute "data-part" "find"
        , attribute "aria-label" "Find by label"
        , placeholder "Find by label"
        , value config.words
        , onInput config.onType
        ]
        []


{-| What the backlog says when no bead has labels matching the words.
-}
nothingFound : String -> Html msg
nothingFound words =
    p [] [ text ("No bead has labels matching “" ++ words ++ "”") ]


{-| One project of the backlog: its name line, a button that folds it, over its
beads as trees grouped by epic, as Backlog.groups has them, or a line that says
there is none. A folded project is its name line alone. The id of
each bead and epic is a bead link, a ready one is marked "ready", and each has a
button that reads its priority and opens the choices. With an error the name is
over that sentence alone; a readyError's sentence stands over the beads. Each
bead and epic has a checkbox. A bead or epic in progress that sessionOf gives a
session has a button naming it. A project that takes no start says, under its
name, which folder it would have to be in. A bead whose id is in above is marked
as listed for a match under it, and while searching an epic with nothing listed
under it says nothing of that.
-}
backlogProject :
    { name : String
    , beads : List Backlog.Item
    , above : Set String
    , searching : Bool
    , error : Maybe String
    , readyError : Maybe String
    , cannotStartOutside : Maybe String
    , count : String
    , folded : Bool
    , onToggle : msg
    , rowId : String -> String
    , marksOf : String -> BeadMarks
    , tickOf : String -> BeadTick
    , onTick : String -> msg
    , onBead : String -> msg
    , onBeadHover : String -> Anchor -> msg
    , onBeadLeave : msg
    , onFocus : String -> msg
    , onOpenChoices : String -> msg
    , onChoose : String -> Int -> msg
    , sessionOf : String -> Maybe { label : String, onPress : msg }
    }
    -> Html msg
backlogProject config =
    let
        ( state, content ) =
            case config.error of
                Just why ->
                    ( "failed", [ backlogFailure why ] )

                Nothing ->
                    ( ifElse (List.isEmpty config.beads) "empty" "listed"
                    , List.filterMap (Maybe.map backlogFailure) [ config.readyError ]
                        ++ backlogBeads config
                    )

        cannotStart : List (Html msg)
        cannotStart =
            case config.cannotStartOutside of
                Just folder ->
                    [ p [ attribute "data-part" "cannot-start" ] [ text ("docket can start sessions only in a directory in " ++ folder) ] ]

                Nothing ->
                    []
    in
    section
        [ attribute "data-piece" "backlog-project"
        , attribute "data-state" state
        ]
        (h2 [] [ backlogHeader config ]
            :: ifElse config.folded [] (cannotStart ++ content)
        )


backlogHeader : { a | name : String, count : String, folded : Bool, onToggle : msg } -> Html msg
backlogHeader config =
    button
        [ attribute "data-part" "header"
        , type_ "button"
        , attribute "aria-expanded" (boolText (not config.folded))
        , onClick config.onToggle
        ]
        [ span [] [ text (ifElse config.folded "▸" "▾") ]
        , span [ attribute "data-part" "name" ] [ text config.name ]
        , span [ attribute "data-part" "count" ] [ text config.count ]
        ]


{-| Why bd could not read a project's beads, as the server words it.
-}
backlogFailure : String -> Html msg
backlogFailure why =
    p [ attribute "data-part" "failure" ] [ text why ]


backlogBeads : BeadConfig { a | beads : List Backlog.Item } msg -> List (Html msg)
backlogBeads config =
    if List.isEmpty config.beads then
        [ noUnclosedBeads [] ]

    else
        List.map (backlogGroup config) (Backlog.groups config.beads)


{-| What the page knows of a listed bead beyond what bd does: whether it has the
focus, whether its priority choices are open, whether a change to it is not yet
sent and why the last one was refused.
-}
type alias BeadMarks =
    { focused : Bool
    , choosing : Bool
    , unsent : Bool
    , refused : Maybe String
    }


{-| Whether a listed bead is ticked, whether its checkbox can be used, and
whether docket can't send its id, which the checkbox then says.
-}
type alias BeadTick =
    { ticked : Bool
    , disabled : Bool
    , unsendable : Bool
    }


{-| What a bead's row or an epic's heading is drawn with.
-}
type alias BeadConfig a msg =
    { a
        | above : Set String
        , searching : Bool
        , rowId : String -> String
        , marksOf : String -> BeadMarks
        , tickOf : String -> BeadTick
        , onTick : String -> msg
        , onBead : String -> msg
        , onBeadHover : String -> Anchor -> msg
        , onBeadLeave : msg
        , onFocus : String -> msg
        , onOpenChoices : String -> msg
        , onChoose : String -> Int -> msg
        , sessionOf : String -> Maybe { label : String, onPress : msg }
    }


{-| A group: the "No epic" heading over its lines, or a level 0 epic as the one
line of a list of its own, so that a line's list depth is its level + 1.
-}
backlogGroup : BeadConfig a msg -> Backlog.Group -> Html msg
backlogGroup config group =
    div [ attribute "data-part" "group" ]
        (case group.epic of
            Just epic ->
                [ ul [] [ backlogItem config (Backlog.Node epic group.below) ] ]

            Nothing ->
                [ h3 [ attribute "data-part" "heading" ] [ text "No epic" ]
                , ul [] (List.map (backlogItem config) group.below)
                ]
        )


{-| A line of the tree: an epic's heading or a bead's row, then what stands
below it. The row does not hold what is below, so a press there is not a press
on the row.
-}
backlogItem : BeadConfig a msg -> Backlog.Node -> Html msg
backlogItem config (Backlog.Node bead below) =
    li []
        (if Backlog.isEpic bead then
            [ epicHeading config bead, belowEpic config below ]

         else if List.isEmpty below then
            [ backlogRow config bead ]

         else
            [ backlogRow config bead, listBelow config below ]
        )


belowEpic : BeadConfig a msg -> List Backlog.Node -> Html msg
belowEpic config below =
    if List.isEmpty below && not config.searching then
        noUnclosedBeads [ attribute "data-below" "" ]

    else
        listBelow config below


{-| The lines one level in from the one above them.
-}
listBelow : BeadConfig a msg -> List Backlog.Node -> Html msg
listBelow config below =
    ul [ attribute "data-below" "" ] (List.map (backlogItem config) below)


epicHeading : BeadConfig a msg -> Backlog.Item -> Html msg
epicHeading config epic =
    h3 (attribute "data-part" "heading" :: focusable config epic.id)
        ([ tickBox config epic.id
         , typeMark epic.kind
         , span [ attribute "data-part" "id" ] [ beadLink config epic.id [ text epic.id ] ]
         , span [ attribute "data-part" "title" ] [ text epic.title ]
         ]
            ++ readyMark epic
            ++ waitingTags epic
            ++ sessionButton config epic
            ++ backlogPriority config epic
        )


backlogRow : BeadConfig a msg -> Backlog.Item -> Html msg
backlogRow config bead =
    div (attribute "data-part" "bead" :: focusable config bead.id)
        ([ tickBox config bead.id
         , typeMark bead.kind
         , span [ attribute "data-part" "id" ] [ beadLink config bead.id [ text bead.id ] ]
         , span [ attribute "data-part" "title" ] [ text bead.title ]
         ]
            ++ readyMark bead
            ++ waitingTags bead
            ++ (span [ attribute "data-part" "status" ] [ text bead.status ]
                    :: sessionButton config bead
               )
            ++ backlogPriority config bead
        )


{-| A bead's type at the start of its line: its emoji, or a tag holding the
type's name when it has none.
-}
typeMark : String -> Html msg
typeMark kind =
    let
        ( shown, classes ) =
            case typeEmoji kind of
                Just emoji ->
                    ( emoji, [] )

                Nothing ->
                    ( kind, [ class "tag" ] )
    in
    span
        ([ attribute "data-part" "type"
         , attribute "role" "img"
         , attribute "aria-label" kind
         , Html.Attributes.title kind
         ]
            ++ classes
        )
        [ text shown ]


typeEmoji : String -> Maybe String
typeEmoji kind =
    case kind of
        "epic" ->
            Just "📦"

        "feature" ->
            Just "✨"

        "bug" ->
            Just "🐛"

        "task" ->
            Just "🔧"

        "chore" ->
            Just "🧹"

        "spike" ->
            Just "🔬"

        "story" ->
            Just "📖"

        "decision" ->
            Just "⚖️"

        "milestone" ->
            Just "🏁"

        _ ->
            Nothing


tickBox : BeadConfig a msg -> String -> Html msg
tickBox config beadId =
    let
        tick : BeadTick
        tick =
            config.tickOf beadId
    in
    input
        ([ type_ "checkbox"
         , attribute "aria-label" ("Select " ++ beadId)
         , checked tick.ticked
         , disabled tick.disabled
         , onClick (config.onTick beadId)
         ]
            ++ (if tick.unsendable then
                    [ title "docket can't send this id to a session" ]

                else
                    []
               )
        )
        []


{-| What lets a bead take the focus: a press on it, and the id it is scrolled to by.
-}
focusable : BeadConfig a msg -> String -> List (Attribute msg)
focusable config beadId =
    [ id (config.rowId beadId)
    , attribute "data-place" (ifElse (config.marksOf beadId).focused "focused" "none")
    , onClick (config.onFocus beadId)
    ]
        ++ (if Set.member beadId config.above then
                [ attribute "data-match" "above" ]

            else
                []
           )


readyMark : Backlog.Item -> List (Html msg)
readyMark bead =
    if bead.ready then
        [ span [ attribute "data-part" "ready" ] [ text "ready" ] ]

    else
        []


{-| The labels that say what a bead waits for, in the order its line shows them.
-}
waitingLabels : List String
waitingLabels =
    [ "triage", "needs-definition", "awaiting-use" ]


{-| A tag for each of the bead's labels that says what it waits for.
-}
waitingTags : Backlog.Item -> List (Html msg)
waitingTags bead =
    waitingLabels
        |> List.filter (\label -> List.member label bead.labels)
        |> List.map beadTag


{-| The button that names the session working on a bead in progress; a press on
it does not reach the line.
-}
sessionButton : BeadConfig a msg -> Backlog.Item -> List (Html msg)
sessionButton config bead =
    case ( bead.status, config.sessionOf bead.id ) of
        ( "in_progress", Just session ) ->
            [ button
                [ type_ "button"
                , attribute "data-part" "session"
                , attribute "aria-label" (session.label ++ ", on the Work tab")
                , stopPropagationOn "click" (Decode.succeed ( session.onPress, True ))
                ]
                [ text session.label ]
            ]

        _ ->
            []


{-| The bead's priority button, then its open choices and its marks.
-}
backlogPriority : BeadConfig a msg -> Backlog.Item -> List (Html msg)
backlogPriority config bead =
    let
        marks : BeadMarks
        marks =
            config.marksOf bead.id
    in
    priorityButton [ attribute "data-part" "priority" ] (config.onOpenChoices bead.id) ("P" ++ String.fromInt bead.priority)
        :: List.filterMap identity
            [ if marks.choosing then
                Just (priorityChoices (config.onChoose bead.id) bead.priority)

              else
                Nothing
            , if marks.unsent then
                Just (span [ attribute "data-part" "unsent" ] [ text "Not sent yet" ])

              else
                Nothing
            , Maybe.map (\why -> span [ attribute "data-part" "refused" ] [ text ("Not applied: " ++ why) ]) marks.refused
            ]


priorityChoices : (Int -> msg) -> Int -> Html msg
priorityChoices onChoose current =
    span [ attribute "data-part" "choices" ]
        (List.map
            (\priority ->
                priorityButton
                    (if priority == current then
                        [ attribute "aria-current" "true" ]

                     else
                        []
                    )
                    (onChoose priority)
                    (String.fromInt priority)
            )
            (List.range 0 4)
        )


{-| A button on a bead, whose press is not also a press on the bead.
-}
priorityButton : List (Attribute msg) -> msg -> String -> Html msg
priorityButton attributes onPress label_ =
    button
        (type_ "button" :: stopPropagationOn "click" (Decode.succeed ( onPress, True )) :: attributes)
        [ text label_ ]


noUnclosedBeads : List (Attribute msg) -> Html msg
noUnclosedBeads attributes =
    p attributes [ text "No unclosed beads" ]


{-| What Work reads when the board has no units and no running sessions.
-}
noAgents : Html msg
noAgents =
    p [ attribute "data-piece" "no-agents", attribute "data-state" "default" ] [ text "No agents at work" ]


{-| The work section: a heading, then the given project pieces.
-}
work : { projects : List ( String, Html msg ) } -> Html msg
work config =
    Keyed.node "section"
        [ id "work", attribute "data-piece" "work", attribute "data-state" "default" ]
        (( "heading", h2 [] [ text "Work" ] ) :: config.projects)


{-| One project in the work section: a header button holding a chevron, the
name, a summary of its units' states and, when folded, how many asks wait;
then, unless folded, the given session pieces. The header says whether a unit
is blocked on the owner, a session waits in its terminal (`inTerminal`) or a
session is idle (`idle`).
-}
workProject :
    { name : String
    , units : List Board.Unit
    , folded : Bool
    , waiting : Int
    , inTerminal : Bool
    , idle : Bool
    , onToggle : msg
    , sessions : List ( String, Html msg )
    }
    -> Html msg
workProject config =
    let
        blockedOnOwner : Bool
        blockedOnOwner =
            List.any (\u -> Tuple.first (unitStanding u) == "blocked on you") config.units
    in
    Keyed.node "div"
        [ class "work-project"
        , attribute "data-piece" "work-project"
        , attribute "data-state" (ifElse config.folded "folded" "unfolded")
        ]
        (( "header", projectHeader config (blockedOnOwner || config.inTerminal || config.idle) )
            :: (if config.folded then
                    []

                else
                    config.sessions
               )
        )


projectHeader : { a | name : String, units : List Board.Unit, folded : Bool, waiting : Int, onToggle : msg } -> Bool -> Html msg
projectHeader config blocked =
    button
        [ class "project-header"
        , attribute "data-part" "header"
        , type_ "button"
        , attribute "aria-expanded" (boolText (not config.folded))
        , attribute "data-blocked" (boolText blocked)
        , onClick config.onToggle
        ]
        ([ span [] [ text (ifElse config.folded "▸" "▾") ]
         , span [ attribute "data-part" "name" ] [ text config.name ]
         ]
            ++ projectSummary config.units
            ++ (if config.folded && config.waiting > 0 then
                    [ span [ attribute "data-part" "waiting" ] [ text (waitingText config.waiting) ] ]

                else
                    []
               )
        )


boolText : Bool -> String
boolText flag =
    ifElse flag "true" "false"


ifElse : Bool -> a -> a -> a
ifElse flag yes no =
    if flag then
        yes

    else
        no


{-| The project header's count of units by state, or nothing when there are
no units to count.
-}
projectSummary : List Board.Unit -> List (Html msg)
projectSummary units =
    let
        states : List ( String, Int )
        states =
            workSummary units
    in
    if List.isEmpty states then
        []

    else
        let
            label : String
            label =
                String.join ", " (List.map (\( state, count ) -> String.fromInt count ++ " " ++ state) states)
        in
        [ span
            [ attribute "data-part" "summary"
            , attribute "role" "img"
            , attribute "aria-label" label
            , Html.Attributes.title label
            ]
            [ text (String.join " " (List.map (\( state, count ) -> unitIcon state ++ String.fromInt count) states)) ]
        ]


{-| How many units are in each state, as the state's name and count, only the
states present, in a fixed order whatever the units' order.
-}
workSummary : List Board.Unit -> List ( String, Int )
workSummary units =
    let
        states : List String
        states =
            List.map (unitStanding >> Tuple.first) units
    in
    [ "ready to land", "blocked on you", "blocked until", "blocked", "working", "stopped", "landed", "other" ]
        |> List.map (\state -> ( state, List.length (List.filter ((==) state) states) ))
        |> List.filter (\( _, count ) -> count > 0)


{-| One session under a project: a line with its label, its status (shown
unless empty, and with `data-marked` when `marked`), whether it runs without
docket, its landing note (with `note`), how many asks wait on the owner (shown
only above zero) and, with
`onMessage`, the Message button; then the given `about` pieces, messages,
message box and unit pieces. `about`, the messages and the box keep their places
whatever comes and goes, so that the box keeps the cursor.
-}
workSession : WorkSessionConfig msg -> Html msg
workSession config =
    workSessionWith [] Nothing (unnamed config.label) config


{-| workSession whose label can be renamed as `naming` says.
-}
renamableWorkSession : List (Attribute msg) -> Naming msg -> WorkSessionConfig msg -> Html msg
renamableWorkSession attributes =
    workSessionWith attributes Nothing


type alias WorkSessionConfig msg =
    { label : String
    , status : String
    , marked : Bool
    , about : List ( String, Html msg ) -- each part under a key of its own
    , withoutDocket : Bool
    , waiting : Int
    , units : List (Html msg)
    , onMessage : Maybe msg
    , messages : List (Html msg)
    , box : Maybe (Html msg)
    , note : Maybe String
    }


{-| workSession with an element id, for the page to scroll to.
-}
identifiedWorkSession : String -> WorkSessionConfig msg -> Html msg
identifiedWorkSession elementId config =
    workSessionWith [ id elementId ] Nothing (unnamed config.label) config


{-| renamableWorkSession with a flag, marked as a status, right after the
status.
-}
flaggedWorkSession : List (Attribute msg) -> String -> Naming msg -> WorkSessionConfig msg -> Html msg
flaggedWorkSession attributes flag =
    workSessionWith attributes (Just flag)


workSessionWith : List (Attribute msg) -> Maybe String -> Naming msg -> WorkSessionConfig msg -> Html msg
workSessionWith attributes flag naming config =
    div (class "work-session" :: attribute "data-piece" "work-session" :: attributes)
        (div [ class "session-line" ]
            (nameParts (unitPart "label" naming.name) naming
                ++ (if config.status == "" then
                        []

                    else
                        [ sessionStatus config.marked config.status ]
                   )
                ++ (case flag of
                        Just words ->
                            [ sessionStatus True words ]

                        Nothing ->
                            []
                   )
                ++ (if config.withoutDocket then
                        [ unitPart "no-docket" "without docket" ]

                    else
                        []
                   )
                ++ (case config.note of
                        Just note ->
                            [ unitPart "landing" note ]

                        Nothing ->
                            []
                   )
                ++ (if config.waiting == 0 then
                        []

                    else
                        [ unitPart "waiting" (waitingText config.waiting) ]
                   )
                ++ renameButton naming
                ++ (case config.onMessage of
                        Just onMessage ->
                            [ messageButton config.label onMessage ]

                        Nothing ->
                            []
                   )
            )
            :: Keyed.node "div" [ attribute "data-part" "about" ] config.about
            :: div [ attribute "data-part" "messages" ] config.messages
            :: Maybe.withDefault (text "") config.box
            :: config.units
        )


sessionStatus : Bool -> String -> Html msg
sessionStatus marked status =
    div
        (attribute "data-part" "status"
            :: (if marked then
                    [ attribute "data-marked" "true" ]

                else
                    []
               )
        )
        [ text status ]


messageButton : String -> msg -> Html msg
messageButton label onPress =
    button
        [ attribute "data-part" "message-button"
        , type_ "button"
        , attribute "aria-label" ("Message " ++ label)
        , onClick onPress
        ]
        [ text "Message" ]


{-| A message not picked up, under its session's line: its text, where it is
(`state`, shown when given), that the page has yet to send it, why docket
refused it or its Dismiss, and, with `onDismiss`, a Dismiss button.
-}
sessionMessage :
    { text : String
    , state : Maybe String
    , unsent : Bool
    , refused : Maybe String
    , onDismiss : Maybe msg
    }
    -> Html msg
sessionMessage config =
    div [ attribute "data-part" "message" ]
        (div [ attribute "data-part" "message-text" ] [ text ("Message: " ++ config.text) ]
            :: List.filterMap identity
                [ Maybe.map (unitPart "message-state") config.state
                , if config.unsent then
                    Just (unitPart "unsent" (unsentLabel False))

                  else
                    Nothing
                , Maybe.map (\why -> unitPart "refused" ("Not sent: " ++ why)) config.refused
                , Maybe.map
                    (\onDismiss -> button [ attribute "data-part" "dismiss", type_ "button", onClick onDismiss ] [ text "Dismiss" ])
                    config.onDismiss
                ]
        )


{-| The box a message to the session called `label` is written in, with Send and
Cancel. Enter sends, as onPlainEnter has it.
-}
messageBox :
    { key : String
    , label : String
    , text : String
    , onType : String -> msg
    , onSend : msg
    , onCancel : msg
    , shift : Maybe (ShiftKey msg)
    }
    -> Html msg
messageBox config =
    div [ attribute "data-part" "message-box" ]
        [ textarea
            ([ id ("message-box-" ++ config.key)
             , attribute "aria-label" ("Message to " ++ config.label)
             , value config.text
             , onInput config.onType
             ]
                ++ onPlainEnter config.shift config.onSend
            )
            []
        , button [ attribute "data-part" "send", type_ "button", onClick config.onSend ] [ text "Send" ]
        , button [ attribute "data-part" "cancel", type_ "button", onClick config.onCancel ] [ text "Cancel" ]
        ]


waitingText : Int -> String
waitingText count =
    if count == 1 then
        "1 thread waiting"

    else
        String.fromInt count ++ " threads waiting"


{-| One unit of work, drawn from its board record: a row holding its icon, its
id (a bead link when the id has a known prefix) and a button with its title,
then its progress when it has one, and, when open, its details. A click on the
row toggles the details; the bead link does not. The state and the icon's
accessible name say how the owner should read it.
-}
unit :
    { open : Bool
    , onToggle : msg
    , prefixes : List String
    , onBead : String -> msg
    , onBeadHover : String -> Anchor -> msg
    , onBeadLeave : msg
    , connection : Connection.State
    }
    -> Board.Unit
    -> Html msg
unit config u =
    let
        ( state, label ) =
            unitStanding u
    in
    div
        [ class "unit", attribute "data-piece" "unit", attribute "data-state" state ]
        (div
            [ class "unit-line", onClick config.onToggle ]
            [ span
                [ attribute "data-part" "icon"
                , attribute "role" "img"
                , attribute "aria-label" label
                , Html.Attributes.title label
                ]
                [ text (unitIcon state) ]
            , span [ attribute "data-part" "id" ]
                (textLinks { prefixes = config.prefixes, onBead = config.onBead, onBeadHover = config.onBeadHover, onBeadLeave = config.onBeadLeave, project = "", onFile = \path _ -> config.onBead path } u.unit)
            , button
                [ attribute "data-part" "line"
                , type_ "button"
                , attribute "aria-expanded"
                    (if config.open then
                        "true"

                     else
                        "false"
                    )
                ]
                [ span [ attribute "data-part" "title" ] [ text u.title ] ]
            ]
            :: List.filterMap identity
                [ Progress.shown u |> Maybe.map (Progress.line config.connection u >> unitPart "progress") ]
            ++ (if config.open then
                    [ unitDetails config.connection u label ]

                else
                    []
               )
        )


unitDetails : Connection.State -> Board.Unit -> String -> Html msg
unitDetails connection u label =
    div [ attribute "data-part" "details" ]
        (unitPart "standing" label
            :: (if u.stopped then
                    [ unitPart "was" (Tuple.second (unitStanding { u | stopped = False })) ]

                else
                    []
               )
            ++ [ unitPart "step" u.step
               , unitPart "why" u.why
               ]
            ++ List.filterMap identity
                [ unitPartIfPresent "branch" u.branch
                , unitPartIfPresent "land" u.land
                , Progress.shown u |> Maybe.map (\progress -> unitPart "started" ("started " ++ Connection.timeSince connection progress.started))
                ]
            ++ List.map (unitPart "leftover") u.leftovers
        )


unitIcon : String -> String
unitIcon state =
    case state of
        "working" ->
            "▶"

        "blocked on you" ->
            "!"

        "blocked until" ->
            "◷"

        "blocked" ->
            "‖"

        "ready to land" ->
            "✓"

        "landed" ->
            "○"

        "stopped" ->
            "■"

        _ ->
            "?"


unitStanding : Board.Unit -> ( String, String )
unitStanding u =
    if u.stopped then
        ( "stopped", "stopped" )

    else if u.standing == "done" then
        ( "ready to land", "ready to land" )

    else if Board.blockedOnOwner u then
        ( "blocked on you", "blocked on you" )

    else if u.standing == "blocked" && u.until /= "" then
        ( "blocked until", "blocked until " ++ u.until )

    else if u.standing == "blocked" || u.standing == "working" || u.standing == "landed" then
        ( u.standing, u.standing )

    else if u.standing == "" then
        ( "other", "unknown" )

    else
        ( "other", u.standing )


unitPart : String -> String -> Html msg
unitPart name value =
    div [ attribute "data-part" name ] [ text value ]


unitPartIfPresent : String -> String -> Maybe (Html msg)
unitPartIfPresent name value =
    if value == "" then
        Nothing

    else
        Just (unitPart name value)


{-| What the file panel holds: nothing yet, the file's text, the text with the tokens that colour it, an image as its type and base64 data, or why there is none.
-}
type FileContent
    = FileLoading
    | FileShown String
    | FileColoured String (List RichText.Token)
    | FileImage String String
    | FileFailed String


{-| The panel over the board that shows a file, its path first, a close button
always, and the file's text in one block that keeps its line breaks.
-}
filePanel : { path : String, content : FileContent, line : Maybe Int, onClose : msg } -> Html msg
filePanel config =
    div
        [ class "file-panel"
        , id "file-panel"
        , attribute "data-piece" "file-panel"
        , attribute "data-state" (fileState config.content)
        ]
        (div [ class "file-head" ]
            [ span [ attribute "data-part" "path", class "file-path" ] [ text config.path ]
            , button [ attribute "data-part" "close", onClick config.onClose ] [ text "Close" ]
            ]
            :: viewFileContent config.line config.content
        )


fileState : FileContent -> String
fileState content =
    case content of
        FileLoading ->
            "loading"

        FileShown _ ->
            "shown"

        FileColoured _ _ ->
            "shown"

        FileImage _ _ ->
            "shown"

        FileFailed _ ->
            "error"


viewFileContent : Maybe Int -> FileContent -> List (Html msg)
viewFileContent line content =
    case content of
        FileLoading ->
            []

        FileShown body ->
            [ lazyViewFileText line body ]

        FileColoured _ tokens ->
            [ lazyViewColouredText line tokens ]

        FileImage mime data ->
            [ img [ attribute "data-part" "image", class "file-image", src ("data:" ++ mime ++ ";base64," ++ data) ] [] ]

        FileFailed error ->
            [ div [ attribute "data-part" "error", class "file-error" ] [ text error ] ]


{-| Lazy, because a big file is one element per line and the page renders on
every poll and keystroke while the panel is open; the file and its marked line
change only when the panel does.
-}
lazyViewFileText : Maybe Int -> String -> Html msg
lazyViewFileText =
    Html.Lazy.lazy2 (\line body -> viewFileText line body)


viewFileText : Maybe Int -> String -> Html msg
viewFileText line body =
    div [ attribute "data-part" "text", class "file-text", style "white-space" "pre-wrap" ]
        (List.indexedMap (\index lineText -> viewFileLine line index [ text lineText ]) (fileLines body))


{-| Lazy as lazyViewFileText is; the tokens are split into lines only when drawn.
-}
lazyViewColouredText : Maybe Int -> List RichText.Token -> Html msg
lazyViewColouredText =
    Html.Lazy.lazy2 (\line tokens -> viewColouredText line tokens)


viewColouredText : Maybe Int -> List RichText.Token -> Html msg
viewColouredText line tokens =
    div [ attribute "data-part" "text", class "file-text file-text-coloured", style "white-space" "pre-wrap" ]
        (List.indexedMap (\index lineTokens -> viewFileLine line index (viewPieces lineTokens)) (tokenLines tokens))


viewFileLine : Maybe Int -> Int -> List (Html msg) -> Html msg
viewFileLine marked index content =
    let
        number : Int
        number =
            index + 1
    in
    span
        ([ attribute "data-part" "line"
         , attribute "data-line" (String.fromInt number)
         , id ("file-line-" ++ String.fromInt number)
         ]
            ++ (if marked == Just number then
                    [ attribute "data-marked" "true", class "file-line-marked" ]

                else
                    []
               )
        )
        content


{-| A file's text as its lines, each keeping the break that ended it; a final
break ends the last line without starting another.
-}
fileLines : String -> List String
fileLines body =
    case List.reverse (String.split "\n" body) of
        "" :: brokenLines ->
            List.reverse (List.map (\l -> l ++ "\n") brokenLines)

        last :: brokenLines ->
            List.reverse (last :: List.map (\l -> l ++ "\n") brokenLines)

        [] ->
            []


{-| Tokens as lines, cut where fileLines cuts their text: a token that runs over
several lines is cut into one of its class on each.
-}
tokenLines : List RichText.Token -> List (List RichText.Token)
tokenLines tokens =
    let
        ( unbroken, linesReversed ) =
            List.foldl
                (\token lines -> List.foldl (addToLines token.class) lines (fileLines token.text))
                ( [], [] )
                tokens
    in
    if List.isEmpty unbroken then
        List.reverse linesReversed

    else
        List.reverse (List.reverse unbroken :: linesReversed)


{-| Adds a part of a token to the line being built, whose tokens are last first,
and ends that line if the part ends in a break.
-}
addToLines : String -> String -> ( List RichText.Token, List (List RichText.Token) ) -> ( List RichText.Token, List (List RichText.Token) )
addToLines tokenClass part ( current, linesReversed ) =
    let
        longer : List RichText.Token
        longer =
            { class = tokenClass, text = part } :: current
    in
    if String.endsWith "\n" part then
        ( [], List.reverse longer :: linesReversed )

    else
        ( longer, linesReversed )
