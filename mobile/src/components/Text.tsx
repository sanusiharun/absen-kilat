// Text and TextInput with Plus Jakarta Sans applied. Import these instead of the
// react-native ones: React 19 ignores defaultProps on them, so there is no
// global default font.
import {
  StyleProp,
  StyleSheet,
  Text as RNText,
  TextInput as RNTextInput,
  TextInputProps,
  TextProps,
  TextStyle,
} from 'react-native';

import { jakartaFamily } from '@/src/lib/font';

// ponytail: a nested <Text> without its own fontWeight gets Regular rather than
// the parent's weight; give it an explicit fontWeight if that ever matters.
function withFont(style: StyleProp<TextStyle>): StyleProp<TextStyle> {
  const flat = StyleSheet.flatten(style) ?? {};
  if (flat.fontFamily) return style;
  // fontWeight is reset so the platform does not fake-bold an already bold face.
  return [style, { fontFamily: jakartaFamily(flat.fontWeight), fontWeight: 'normal' }];
}

export function Text({ style, ...props }: TextProps) {
  return <RNText {...props} style={withFont(style)} />;
}

export function TextInput({ style, ...props }: TextInputProps) {
  return <RNTextInput {...props} style={withFont(style)} />;
}
