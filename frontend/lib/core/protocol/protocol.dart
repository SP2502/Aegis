import 'dart:convert';
import 'dart:typed_data';

const protocolVersion = 1;
const maxFrameBytes = 1048576;
typedef Json = Map<String, dynamic>;

class BackendException implements Exception {
  const BackendException(this.code, this.message, {this.committed = false});
  final String code;
  final String message;
  final bool committed;
  @override
  String toString() => '$code: $message';
}

class RpcRequest {
  const RpcRequest(this.id, this.operation, this.payload);
  final String id;
  final String operation;
  final Json payload;
  Json toJson() => {
    'protocol_version': protocolVersion,
    'request_id': id,
    'operation': operation,
    'payload': payload,
  };
}

class RpcResponse {
  const RpcResponse(this.id, this.result);
  final String id;
  final Object? result;
  factory RpcResponse.decode(Uint8List bytes, String expectedId) {
    final Object? decoded;
    try {
      decoded = jsonDecode(utf8.decode(bytes, allowMalformed: false));
    } catch (_) {
      throw const BackendException(
        'INVALID_RESPONSE',
        'Invalid UTF-8 JSON response.',
      );
    }
    if (decoded is! Map<String, dynamic>) {
      throw const BackendException(
        'INVALID_RESPONSE',
        'Expected a response object.',
      );
    }
    if (decoded['protocol_version'] != protocolVersion) {
      throw const BackendException(
        'PROTOCOL_VERSION_MISMATCH',
        'Backend protocol is not version 1.',
      );
    }
    if (decoded['request_id'] != expectedId || decoded['success'] is! bool) {
      throw const BackendException(
        'INVALID_RESPONSE',
        'Response metadata did not match the request.',
      );
    }
    if (decoded['success'] == true) {
      if (decoded['error'] != null) {
        throw const BackendException(
          'INVALID_RESPONSE',
          'Contradictory response.',
        );
      }
      return RpcResponse(expectedId, decoded['result']);
    }
    final error = decoded['error'];
    if (error is! Map<String, dynamic> ||
        error['code'] is! String ||
        error['message'] is! String) {
      throw const BackendException(
        'INVALID_RESPONSE',
        'Missing structured backend error.',
      );
    }
    throw BackendException(
      error['code'] as String,
      error['message'] as String,
      committed: error['committed'] == true,
    );
  }
}

Uint8List encodeFrame(RpcRequest request) {
  final body = utf8.encode(jsonEncode(request.toJson()));
  if (body.isEmpty || body.length > maxFrameBytes) {
    throw const BackendException(
      'MESSAGE_TOO_LARGE',
      'Request exceeds the protocol limit.',
    );
  }
  final out = Uint8List(body.length + 4);
  ByteData.sublistView(out).setUint32(0, body.length, Endian.big);
  out.setRange(4, out.length, body);
  return out;
}

/// Incremental, bounded framing: arbitrary socket reads may contain partial frames.
class FrameDecoder {
  static const _maximumBuffered = maxFrameBytes + 4;
  Uint8List _buffer = Uint8List(256);
  int _start = 0;
  int _end = 0;

  List<Uint8List> add(List<int> chunk) {
    final frames = <Uint8List>[];
    var offset = 0;
    while (offset < chunk.length) {
      _makeRoom(1);
      final available = _buffer.length - _end;
      final remaining = chunk.length - offset;
      final count = remaining < available ? remaining : available;
      _buffer.setRange(_end, _end + count, chunk, offset);
      _end += count;
      offset += count;
      _decodeAvailable(frames);
      if (count == 0) {
        throw const BackendException(
          'MESSAGE_TOO_LARGE',
          'Incoming frame exceeds the protocol limit.',
        );
      }
    }
    _decodeAvailable(frames);
    return frames;
  }

  void _decodeAvailable(List<Uint8List> frames) {
    while (_end - _start >= 4) {
      final n = ByteData.sublistView(
        _buffer,
        _start,
        _start + 4,
      ).getUint32(0, Endian.big);
      if (n == 0 || n > maxFrameBytes) {
        throw const BackendException(
          'MESSAGE_TOO_LARGE',
          'Invalid frame length.',
        );
      }
      if (_end - _start < n + 4) break;
      final bodyStart = _start + 4;
      frames.add(Uint8List.fromList(_buffer.sublist(bodyStart, bodyStart + n)));
      _start = bodyStart + n;
    }
    if (_start == _end) {
      _start = 0;
      _end = 0;
    }
  }

  void _makeRoom(int required) {
    if (_buffer.length - _end >= required) return;
    if (_start > 0) {
      _buffer.setRange(0, _end - _start, _buffer, _start);
      _end -= _start;
      _start = 0;
      if (_buffer.length - _end >= required) return;
    }
    if (_buffer.length >= _maximumBuffered) return;
    final needed = _end + required;
    var capacity = _buffer.length;
    while (capacity < needed && capacity < _maximumBuffered) {
      final doubled = capacity * 2;
      capacity = doubled < needed ? needed : doubled;
      if (capacity > _maximumBuffered) capacity = _maximumBuffered;
    }
    final grown = Uint8List(capacity);
    grown.setRange(0, _end, _buffer);
    _buffer = grown;
  }

  bool get incomplete => _end != _start;
}

Duration requestTimeout(String operation) =>
    operation == 'intelligence.getDatasetInfo'
    ? const Duration(seconds: 75)
    : operation == 'safesearch.verify'
    ? const Duration(seconds: 20)
    : operation.startsWith('network.') &&
          !{
            'network.getStatus',
            'network.getRecoveryStatus',
          }.contains(operation)
    ? const Duration(seconds: 95)
    : const Duration(seconds: 10);
